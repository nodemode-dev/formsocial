import { onAndroid, saveTextFile, saveUrlFile } from '../../android';
import { api, ApiError } from '../../api/client';
import { ROUTES, type App, type Asset, type PlatformSpec, type Post, type PostStatus } from '../../api/types';
import { icon, type IconName } from '../../ui/kit/icons';

export interface User { id: string; name: string; display: string; role: string }

export const STATUS_LABEL: Record<PostStatus, string> = {
  draft: 'Draft', in_review: 'In review', approved: 'Approved', scheduled: 'Scheduled', published: 'Published', archived: 'Archived',
};
export const STATUSES: PostStatus[] = ['draft', 'in_review', 'approved', 'scheduled', 'published', 'archived'];

export const NEXT: Record<PostStatus, PostStatus[]> = {
  draft: ['in_review', 'archived'],
  in_review: ['approved', 'draft', 'archived'],
  approved: ['scheduled', 'draft', 'archived'],
  scheduled: ['published', 'approved', 'archived'],
  published: ['archived'],
  archived: ['draft'],
};

export const MOVE_LABEL: Record<PostStatus, string> = {
  draft: 'Back to draft', in_review: 'Ask for review', approved: 'Approve', scheduled: 'Schedule', published: 'Mark as published', archived: 'Archive',
};

export const PLATFORM_ICON: Record<string, string> = { x: 'X', youtube: 'YT', instagram: 'IG', threads: 'TH', tiktok: 'TT', linkedin: 'IN', reddit: 'RD', bluesky: 'BS', discord: 'DC' };

export function ago(ms: number): string {
  if (!ms) return '';
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  if (s < 86400 * 7) return `${Math.floor(s / 86400)} d ago`;
  return new Date(ms).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
}

export const when = (ms: number): string => ms ? new Date(ms).toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }) : '';
export const secs = (ms: number): string => `${(ms / 1000).toFixed(1)} s`;
export const initials = (name: string): string => name.trim().split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join('') || '?';
export const sizeLabel = (a: Asset): string => a.aspect || (a.width && a.height ? `${a.width}x${a.height}` : a.kind);
export const ratio = (a: Asset): string => a.width && a.height ? `${a.width} / ${a.height}` : aspectRatio(a.aspect);

export function aspectRatio(aspect: string): string {
  const m = /^(\d+)x(\d+)$/.exec(aspect);
  return m ? `${m[1]} / ${m[2]}` : '16 / 9';
}

export function toLocalInput(ms: number): string {
  if (!ms) return '';
  const d = new Date(ms);
  const p = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

export function fromLocalInput(v: string): number {
  if (!v) return 0;
  const t = new Date(v).getTime();
  return Number.isFinite(t) ? t : 0;
}

export function sentence(e: unknown, fallback = 'That did not work. Try again.'): string {
  if (e instanceof ApiError) {
    if (e.status === 0 || e.code === 'http_502' || e.code === 'http_504') return 'The server cannot be reached. Check that FormSocial is running.';
    const m = e.message.trim();
    if (!m) return fallback;
    const s = m.charAt(0).toUpperCase() + m.slice(1);
    return /[.!?]$/.test(s) ? s : `${s}.`;
  }
  if (e instanceof TypeError) return 'The server cannot be reached. Check that FormSocial is running.';
  return fallback;
}

export const isStatus = (e: unknown, status: number): boolean => e instanceof ApiError && e.status === status;

export function emptyHtml(ic: IconName, title: string, note: string, extra = ''): string {
  return `<div class="fs-empty" hidden><span class="fs-empty-icon">${icon(ic, 18)}</span><span class="fs-empty-title">${title}</span><span class="fs-empty-note">${note}</span>${extra}</div>`;
}

let usersP: Promise<Map<string, User>> | null = null;
export function users(fresh = false): Promise<Map<string, User>> {
  if (!usersP || fresh) {
    usersP = api.get<{ users: User[] }>(ROUTES.auth + '/users').then((r) => new Map(r.users.map((u) => [u.id, u]))).catch(() => { usersP = null; return new Map<string, User>(); });
  }
  return usersP;
}
export const nameOf = (m: Map<string, User>, id: string): string => { const u = m.get(id); return u ? (u.display || u.name) : 'someone'; };

let appsP: Promise<App[]> | null = null;
export function apps(fresh = false): Promise<App[]> {
  if (!appsP || fresh) appsP = api.get<{ apps: App[] }>(ROUTES.posts + '/apps').then((r) => r.apps).catch(() => { appsP = null; return []; });
  return appsP;
}

let platformsP: Promise<PlatformSpec[]> | null = null;
export function platforms(): Promise<PlatformSpec[]> {
  if (!platformsP) platformsP = api.get<{ platforms: PlatformSpec[] }>(ROUTES.posts + '/platforms').then((r) => r.platforms).catch(() => { platformsP = null; return []; });
  return platformsP;
}

export async function allPosts(filter = ''): Promise<Post[]> {
  const out: Post[] = [];
  let after = '';
  for (let i = 0; i < 20; i++) {
    const r = await api.get<{ posts: Post[]; next: string }>(`${ROUTES.posts}?limit=200${filter}${after ? `&after=${encodeURIComponent(after)}` : ''}`);
    out.push(...r.posts);
    if (!r.next) break;
    after = r.next;
  }
  return out;
}

export interface Summary { total: number; statuses: Record<PostStatus, number>; series: Array<{ series: string; count: number }>; without_series: number }
export const summary = (): Promise<Summary> => api.get<Summary>(`${ROUTES.posts}/summary`);

const details = new Map<string, { at: number; p: Promise<Post | null> }>();
const waiting: Array<() => void> = [];
let running = 0;
function slot(): Promise<void> {
  if (running < 4) { running += 1; return Promise.resolve(); }
  return new Promise((r) => waiting.push(() => { running += 1; r(); }));
}
function release(): void { running -= 1; waiting.shift()?.(); }

export function postDetail(id: string, updatedAt = 0): Promise<Post | null> {
  const had = details.get(id);
  if (had && (!updatedAt || had.at >= updatedAt)) return had.p;
  const p = slot().then(() => api.get<Post>(`${ROUTES.posts}/${encodeURIComponent(id)}`)).then((x) => x, (e: unknown) => { if (isStatus(e, 404)) return null; details.delete(id); throw e; }).finally(release);
  details.set(id, { at: updatedAt || Date.now(), p });
  return p;
}
export function rememberDetail(p: Post): void { if (p.variants && p.assets) details.set(p.id, { at: p.updated_at, p: Promise.resolve(p) }); }
export function forgetDetail(id: string): void { details.delete(id); }

export const fileUrl = (assetId: string): string => `${ROUTES.media}/${encodeURIComponent(assetId)}/file`;
export const posterUrl = (assetId: string): string => `${ROUTES.media}/${encodeURIComponent(assetId)}/poster`;

export function download(url: string, name = ''): void {
  if (onAndroid()) { void saveUrlFile(url, name); return; }
  const a = document.createElement('a');
  a.href = url;
  a.download = '';
  a.rel = 'noopener';
  document.body.append(a);
  a.click();
  a.remove();
}

export function saveText(name: string, text: string, type = 'text/plain'): void {
  if (onAndroid()) { void saveTextFile(name, type, text); return; }
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function copyText(text: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(text); return true; } catch {
    const t = document.createElement('textarea');
    t.value = text;
    t.style.position = 'fixed';
    t.style.opacity = '0';
    document.body.append(t);
    t.select();
    const ok = document.execCommand('copy');
    t.remove();
    return ok;
  }
}

export function debounce<A extends unknown[]>(fn: (...a: A) => void, ms: number): ((...a: A) => void) & { flush(): void; cancel(): void } {
  let timer = 0;
  let last: A | null = null;
  const d = (...a: A): void => { last = a; window.clearTimeout(timer); timer = window.setTimeout(() => { const x = last; last = null; if (x) fn(...x); }, ms); };
  d.flush = (): void => { window.clearTimeout(timer); const x = last; last = null; if (x) fn(...x); };
  d.cancel = (): void => { window.clearTimeout(timer); last = null; };
  return d;
}

export interface Focus { view: 'posts' | 'review' | ''; postId: string; status: string }
export const focus: Focus = { view: '', postId: '', status: '' };

export function grow(t: HTMLTextAreaElement): void {
  if (!t.isConnected || t.closest('[hidden]')) { t.dataset.grow = '1'; return; }
  delete t.dataset.grow;
  const top = t.closest<HTMLElement>('.fs-view');
  const keep = top?.scrollTop ?? 0;
  t.style.height = 'auto';
  t.style.height = `${t.scrollHeight + 2}px`;
  if (top && top.scrollTop !== keep) top.scrollTop = keep;
}

export function growAll(root: HTMLElement): void {
  for (const t of Array.from(root.querySelectorAll<HTMLTextAreaElement>('textarea[data-grow="1"]'))) grow(t);
}
