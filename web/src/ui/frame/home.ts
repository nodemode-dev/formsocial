import { api } from '../../api/client';
import { ROUTES, type Account, type Job, type PlatformSpec, type Post, type PostStatus, type Review, type Subscription } from '../../api/types';
import { formatKeys } from '../kit/commands';
import { el, patchList, q, setClass, setHidden, setStyleVar, setText, setTitle } from '../kit/dom';
import { icon, type IconName } from '../kit/icons';
import type { View, ViewContext } from './api';

const STATUSES: Array<{ st: PostStatus; label: string; sub: string }> = [
  { st: 'draft', label: 'Draft', sub: 'Being written' },
  { st: 'in_review', label: 'In review', sub: 'Waiting for a reviewer' },
  { st: 'approved', label: 'Approved', sub: 'Ready to schedule' },
  { st: 'scheduled', label: 'Scheduled', sub: 'Nothing goes out today' },
  { st: 'published', label: 'Published', sub: 'Out in the world' },
  { st: 'archived', label: 'Archived', sub: 'Put away' },
];
const STATUS_LABEL: Record<string, string> = Object.fromEntries(STATUSES.map((s) => [s.st, s.label]));
const PLATFORMS_FALLBACK = ['X', 'Threads', 'Instagram', 'TikTok', 'YouTube', 'LinkedIn', 'Reddit'];

interface User { id: string; name: string; display: string; role: string }
interface SpeechStatus { configured: boolean; subscription: Subscription | null; error: string }
interface Counted { posts: Post[]; next: string }

async function safe<T>(path: string): Promise<T | null> {
  try { return await api.get<T>(path); } catch { return null; }
}

function ago(ms: number): string {
  if (!ms) return '';
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  if (s < 86400 * 7) return `${Math.floor(s / 86400)} d ago`;
  return new Date(ms).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

const when = (ms: number): string => ms ? new Date(ms).toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }) : '';
const clock = (ms: number): string => ms ? new Date(ms).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' }) : '';
const sameDay = (a: number, b: Date): boolean => { const d = new Date(a); return d.getFullYear() === b.getFullYear() && d.getMonth() === b.getMonth() && d.getDate() === b.getDate(); };
const initials = (name: string): string => name.trim().split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join('') || '?';
const caps = (combo: string): string => combo.split('+').map((k) => `<span class="fs-key">${formatKeys(k)}</span>`).join('');

function empty(ic: IconName, title: string, text: string, button?: { label: string; act: string }): string {
  return `<div class="fs-empty is-compact" hidden><span class="fs-empty-icon">${icon(ic, 18)}</span><span class="fs-empty-title">${title}</span><span class="fs-empty-note">${text}</span>${button ? `<button class="fs-btn fs-btn-sm" type="button" data-home="${button.act}">${button.label}</button>` : ''}</div>`;
}

function greeting(name: string): string {
  const h = new Date().getHours();
  const part = h < 5 ? 'Good evening' : h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening';
  const first = name.trim().split(/\s+/)[0] ?? '';
  return first ? `${part}, ${first}` : part;
}

export function homeView(): View {
  let ctx: ViewContext | null = null;
  let root: HTMLElement | null = null;
  let visible = false;
  let dirty = false;
  let users = new Map<string, string>();
  const timers = new Map<string, number>();

  const later = (key: string, fn: () => void): void => {
    if (!visible) { dirty = true; return; }
    window.clearTimeout(timers.get(key));
    timers.set(key, window.setTimeout(fn, 300));
  };

  const block = (sel: string, items: number): void => {
    if (!root) return;
    const b = q(root, sel);
    setClass(b, 'is-loading', false);
    setHidden(q(b, '.fs-empty'), items > 0);
  };

  async function loadUsers(): Promise<void> {
    const out = await safe<{ users: User[] }>(ROUTES.auth + '/users');
    users = new Map((out?.users ?? []).map((u) => [u.id, u.display || u.name]));
  }

  async function loadPipeline(): Promise<void> {
    if (!root) return;
    const r = root;
    const today = new Date();
    const [sum, inReview, sched] = await Promise.all([
      safe<{ statuses: Record<PostStatus, number> }>(`${ROUTES.posts}/summary`),
      safe<Counted>(`${ROUTES.posts}?status=in_review&limit=200`),
      safe<Counted>(`${ROUTES.posts}?status=scheduled&limit=200`),
    ]);
    const lists: Array<Counted | null> = [sum && { posts: [], next: '' }, inReview, null, sched];
    let todayOut = 0;
    STATUSES.forEach((s) => {
      const tile = q(r, `.fs-stat[data-st="${s.st}"]`);
      setText(q(tile, '.fs-stat-count'), sum ? String(sum.statuses[s.st] ?? 0) : '0');
      if (s.st === 'scheduled') {
        todayOut = (sched?.posts ?? []).filter((p) => sameDay(p.publish_at, today)).length;
        setText(q(tile, '.fs-stat-sub'), todayOut ? `${todayOut} ${todayOut === 1 ? 'goes' : 'go'} out today` : s.sub);
      }
    });
    const review = sum ? (sum.statuses.in_review ?? 0) : (inReview?.posts.length ?? 0);
    const parts: string[] = [];
    if (review) parts.push(`${review} ${review === 1 ? 'post waits' : 'posts wait'} for review.`);
    if (todayOut) parts.push(`${todayOut} ${todayOut === 1 ? 'goes' : 'go'} out today.`);
    setText(q(r, '.fs-page-sub'), parts.length ? parts.join(' ') : lists.every((l) => l === null) ? 'Posts arrive here once the server has them.' : 'Nothing waits for you right now.');
    const scheduled = [...(lists[3]?.posts ?? [])].filter((p) => p.publish_at >= Date.now() - 60000).sort((a, b) => a.publish_at - b.publish_at).slice(0, 5);
    patchList(q(r, '[data-list="coming"]'), scheduled, {
      key: (p) => p.id,
      create: (p) => { const n = postRow(); paintComing(n, p); return n; },
      update: (n, p) => paintComing(n, p),
    });
    block('[data-block="coming"]', scheduled.length);
    void loadReview(lists[1]?.posts ?? null);
  }

  async function loadReview(inReview: Post[] | null): Promise<void> {
    if (!root) return;
    const r = root;
    const [queue, posts] = await Promise.all([
      safe<{ reviews: Review[] }>(`${ROUTES.review}/queue`),
      inReview ? Promise.resolve({ posts: inReview, next: '' }) : safe<Counted>(`${ROUTES.posts}?status=in_review&limit=200`),
    ]);
    const byId = new Map((posts?.posts ?? []).map((p) => [p.id, p]));
    const rows = (queue?.reviews ?? []).slice(0, 6).map((rv) => ({ rv, post: byId.get(rv.post_id) }));
    patchList(q(r, '[data-list="review"]'), rows, {
      key: (x) => x.rv.id,
      create: (x) => { const n = postRow(); paintReview(n, x.rv, x.post); return n; },
      update: (n, x) => paintReview(n, x.rv, x.post),
    });
    setText(q(r, '[data-count="review"]'), String(queue?.reviews.length ?? 0));
    block('[data-block="review"]', rows.length);
  }

  async function loadRecent(): Promise<void> {
    if (!root) return;
    const out = await safe<Counted>(`${ROUTES.posts}?limit=8`);
    const posts = out?.posts ?? [];
    patchList(q(root, '[data-list="recent"]'), posts, {
      key: (p) => p.id,
      create: (p) => {
        const n = el(`<button class="fs-card" type="button"><span class="fs-card-preview is-blank">${icon('posts', 22)}<span class="fs-badge"></span></span><span class="fs-card-body"><span class="fs-card-name"></span><span class="fs-card-meta"></span></span></button>`);
        paintCard(n, p);
        return n;
      },
      update: (n, p) => paintCard(n, p),
    });
    block('[data-block="recent"]', posts.length);
  }

  async function loadCredits(): Promise<void> {
    if (!root) return;
    const b = q(root, '[data-block="credits"]');
    const s = await safe<SpeechStatus>(`${ROUTES.speech}/status`);
    const sub = s?.subscription ?? null;
    setHidden(q(b, '.fs-home-credits'), !sub);
    setClass(b, 'is-loading', false);
    setHidden(q(b, '.fs-empty'), !!sub);
    if (s && !s.configured) setText(q(b, '.fs-empty-note'), 'Add your ElevenLabs key in Settings to make voice, sound and music.');
    else if (s?.error) setText(q(b, '.fs-empty-note'), s.error);
    if (!sub) return;
    const used = sub.credits_limit ? Math.min(1, sub.credits_left / sub.credits_limit) : 0;
    setText(q(b, '[data-k="tier"]'), sub.tier || 'Unknown plan');
    setText(q(b, '[data-k="left"]'), `${sub.credits_left.toLocaleString()} of ${sub.credits_limit.toLocaleString()} credits left`);
    setText(q(b, '[data-k="resets"]'), sub.resets_at ? `Resets ${new Date(sub.resets_at).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}` : '');
    const meter = q(b, '.fs-meter');
    setStyleVar(meter, '--fs-meter', `${Math.round(used * 100)}%`);
    setClass(meter, 'is-warn', used < 0.2 && used >= 0.05);
    setClass(meter, 'is-bad', used < 0.05);
  }

  async function loadAccounts(): Promise<void> {
    if (!root) return;
    const out = await safe<{ accounts: Account[] }>(ROUTES.accounts);
    const list = out?.accounts ?? [];
    patchList(q(root, '[data-list="accounts"]'), list, {
      key: (a) => a.id,
      create: (a) => { const n = el(`<div class="fs-row"><span class="fs-row-icon">${icon('link', 16)}</span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-badge"></span></div>`); paintAccount(n, a); return n; },
      update: (n, a) => paintAccount(n, a),
    });
    block('[data-block="accounts"]', list.length);
  }

  async function loadJobs(): Promise<void> {
    if (!root) return;
    const out = await safe<{ jobs: Job[] }>(ROUTES.jobs);
    const all = out?.jobs ?? [];
    const list = [...all.filter((j) => j.status === 'running' || j.status === 'queued'), ...all.filter((j) => j.status !== 'running' && j.status !== 'queued')].slice(0, 6);
    patchList(q(root, '[data-list="jobs"]'), list, {
      key: (j) => j.id,
      create: (j) => { const n = el('<div class="fs-activity-row"><span class="fs-activity-time"></span><span class="fs-activity-main"><span class="fs-activity-tool"></span><span class="fs-activity-text"></span></span></div>'); paintJob(n, j); return n; },
      update: (n, j) => paintJob(n, j),
    });
    block('[data-block="jobs"]', list.length);
  }

  async function loadPlatforms(): Promise<void> {
    if (!root) return;
    const out = await safe<{ platforms: PlatformSpec[] }>(`${ROUTES.posts}/platforms`);
    const names = out?.platforms.length ? out.platforms.map((p) => p.name) : PLATFORMS_FALLBACK;
    patchList(q(root, '.fs-home-formats'), names, {
      key: (n) => n,
      create: (n) => { const c = el('<span class="fs-format"></span>'); setText(c, n.toUpperCase()); return c; },
      update: () => undefined,
    });
  }

  const postRow = (): HTMLElement => el(`<div class="fs-row" tabindex="0" role="button"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-mono"></span><span class="fs-badge"></span></span></div>`);

  function paintReview(n: HTMLElement, rv: Review, post: Post | undefined): void {
    const who = users.get(rv.requested_by) ?? 'someone';
    n.dataset.post = rv.post_id;
    setText(q(n, '.fs-row-avatar'), initials(who));
    setText(q(n, '.fs-row-title'), post?.title || 'Untitled post');
    setText(q(n, '.fs-row-sub'), `Requested by ${who} · ${ago(rv.created_at)}`);
    setText(q(n, '.fs-row-meta .fs-mono'), '');
    const badge = q(n, '.fs-badge');
    badge.dataset.st = 'in_review';
    setText(badge, 'In review');
  }

  function paintComing(n: HTMLElement, p: Post): void {
    n.dataset.post = p.id;
    setText(q(n, '.fs-row-avatar'), initials(users.get(p.created_by) ?? p.title));
    setText(q(n, '.fs-row-title'), p.title || 'Untitled post');
    setText(q(n, '.fs-row-sub'), p.series || p.caption.slice(0, 80));
    setText(q(n, '.fs-row-meta .fs-mono'), when(p.publish_at));
    const badge = q(n, '.fs-badge');
    badge.dataset.st = 'scheduled';
    setText(badge, 'Scheduled');
  }

  function paintCard(n: HTMLElement, p: Post): void {
    n.dataset.post = p.id;
    setText(q(n, '.fs-card-name'), p.title || 'Untitled post');
    setTitle(n, p.title || 'Untitled post');
    setText(q(n, '.fs-card-meta'), `Edited ${ago(p.updated_at)}`);
    const badge = q(n, '.fs-badge');
    badge.dataset.st = p.status;
    setText(badge, STATUS_LABEL[p.status] ?? p.status);
  }

  function paintAccount(n: HTMLElement, a: Account): void {
    setText(q(n, '.fs-row-title'), a.label || a.handle);
    setText(q(n, '.fs-row-sub'), `${a.platform} · ${a.handle}`);
    const badge = q(n, '.fs-badge');
    badge.dataset.st = a.state;
    setText(badge, a.state === 'ok' ? 'Working' : a.state === 'expired' ? 'Expired' : a.state === 'failed' ? 'Failed' : 'Not checked');
  }

  function paintJob(n: HTMLElement, j: Job): void {
    for (const c of ['is-running', 'is-done', 'is-error']) setClass(n, c, false);
    setClass(n, j.status === 'running' || j.status === 'queued' ? 'is-running' : j.status === 'done' ? 'is-done' : 'is-error', true);
    setText(q(n, '.fs-activity-time'), clock(j.started_at || j.created_at));
    setText(q(n, '.fs-activity-tool'), j.status === 'running' ? `${j.kind} ${Math.round(j.progress * 100)}%` : j.kind);
    setText(q(n, '.fs-activity-text'), j.error || j.note || (j.status === 'queued' ? 'Waiting to start' : j.status === 'done' ? 'Finished' : j.status === 'cancelled' ? 'Stopped' : ''));
  }

  function loadAll(): void {
    dirty = false;
    void loadUsers().then(() => { void loadPipeline(); });
    void loadRecent();
    const side = root?.querySelector<HTMLElement>('.fs-home-right');
    void Promise.allSettled([loadCredits(), loadAccounts(), loadJobs()]).then(() => { side?.classList.remove('is-loading'); });
    void loadPlatforms();
  }

  const mount = (host: HTMLElement, c: ViewContext): void => {
    ctx = c;
    root = el(`<div class="fs-page fs-home">
  <div class="fs-page-head">
    <div><h1 class="fs-page-title"></h1><p class="fs-page-sub">&nbsp;</p></div>
    <div class="fs-page-actions"><button class="fs-btn" type="button" data-cmd="import">${icon('upload', 14)}Import</button><button class="fs-btn fs-btn-primary" type="button" data-cmd="post-new">${icon('plus', 14)}New post</button></div>
  </div>
  <section class="fs-home-hero" aria-label="Start a post">
    <span class="fs-home-hero-icon">${icon('posts', 26)}</span>
    <div class="fs-home-hero-text">
      <h2 class="fs-home-hero-title">Start a post</h2>
      <p class="fs-home-hero-sub">Write it, voice it with ElevenLabs, get it reviewed, publish it to every account. Drop a script or a video here to begin.</p>
      <div class="fs-home-formats" aria-label="Platforms"></div>
    </div>
    <div class="fs-home-hero-actions">
      <button class="fs-btn fs-btn-primary fs-btn-wide" type="button" data-cmd="post-new">New post${caps('Alt+Mod+N')}</button>
      <button class="fs-btn fs-btn-wide" type="button" data-cmd="post-from-script">Paste a script</button>
      <button class="fs-btn fs-btn-ghost fs-btn-wide" type="button" data-cmd="agent-chat">${icon('agent', 14)}Use your agent</button>
    </div>
  </section>
  <section class="fs-section">
    <div class="fs-section-head"><h2 class="fs-section-title">Pipeline</h2></div>
    <div class="fs-stat-row">${STATUSES.map((s) => `<button class="fs-stat" type="button" data-st="${s.st}"><span class="fs-stat-label"><span class="fs-dot" data-st="${s.st}"></span>${s.label}</span><span class="fs-stat-count">0</span><span class="fs-stat-sub">${s.sub}</span></button>`).join('')}</div>
  </section>
  <div class="fs-home-cols">
    <div class="fs-home-left">
      <section class="fs-section fs-home-block is-loading" data-block="review">
        <div class="fs-section-head"><h2 class="fs-section-title">Waiting for review</h2><span class="fs-badge is-count" data-count="review">0</span><button class="fs-link" type="button" data-home="review">See all</button></div>
        <div class="fs-list" data-list="review"></div>
        ${empty('review', 'Nothing waits for review', 'When someone asks for a review, it shows here.')}
      </section>
      <section class="fs-section fs-home-block is-loading" data-block="coming">
        <div class="fs-section-head"><h2 class="fs-section-title">Coming up</h2><button class="fs-link" type="button" data-home="publish">See all</button></div>
        <div class="fs-list" data-list="coming"></div>
        ${empty('calendar', 'Nothing is scheduled', 'Approved posts you schedule show here with their time.')}
      </section>
      <section class="fs-section fs-home-block is-loading" data-block="recent">
        <div class="fs-section-head"><h2 class="fs-section-title">Recent posts</h2><button class="fs-link" type="button" data-home="posts">See all</button></div>
        <div class="fs-card-grid is-one-row" data-list="recent">${[1, 2, 3, 4].map((i) => `<div class="fs-card is-skeleton" data-key="__s${i}"><span class="fs-card-preview"></span><span class="fs-card-body"><span class="fs-card-name">Post</span><span class="fs-card-meta">Edited</span></span></div>`).join('')}</div>
        ${empty('posts', 'No posts yet', 'Start one with New post, or drop a script above.')}
      </section>
    </div>
    <aside class="fs-home-right is-loading">
      <section class="fs-panel fs-home-block is-loading" data-block="credits">
        <div class="fs-panel-head"><span class="fs-panel-title">${icon('waveform', 14)}ElevenLabs</span><span></span><div class="fs-panel-tools"><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-home="voices">Voices</button></div></div>
        <div class="fs-group-body">
          <div class="fs-home-credits" hidden><span class="fs-home-tier" data-k="tier"></span><span class="fs-home-amount" data-k="left"></span><div class="fs-meter" role="presentation"><span></span></div><span class="fs-note" data-k="resets"></span></div>
          ${empty('waveform', 'ElevenLabs is not set up', 'Add your ElevenLabs key in Settings to make voice, sound and music.', { label: 'Open settings', act: 'prefs-elevenlabs' })}
        </div>
      </section>
      <section class="fs-panel fs-home-block is-loading" data-block="accounts">
        <div class="fs-panel-head"><span class="fs-panel-title">${icon('users', 14)}Accounts</span><span></span><div class="fs-panel-tools"><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-home="prefs-accounts">Manage</button></div></div>
        <div class="fs-group-body"><div class="fs-list" data-list="accounts"></div>${empty('users', 'No accounts yet', 'Add the social accounts you publish to.', { label: 'Add an account', act: 'prefs-accounts' })}</div>
      </section>
      <section class="fs-panel fs-home-block is-loading" data-block="jobs">
        <div class="fs-panel-head"><span class="fs-panel-title">${icon('clock', 14)}Jobs</span><span></span><span></span></div>
        <div class="fs-group-body"><div class="fs-activity" data-list="jobs"></div>${empty('clock', 'Nothing is running', 'Voice, sound, music and video jobs show here while they run.')}</div>
      </section>
    </aside>
  </div>
</div>`);
    host.append(root);
    const r = root;
    setText(q(r, '.fs-page-title'), greeting(c.user.name));

    r.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-home]')?.dataset.home;
      if (act === 'prefs-elevenlabs') { c.openPrefs('elevenlabs'); return; }
      if (act === 'prefs-accounts') { c.openPrefs('accounts'); return; }
      if (act === 'voices') { if (c.commands.get('voices-open')) c.commands.run('voices-open'); else c.openPrefs('elevenlabs'); return; }
      if (act) { c.go(act); return; }
      const stat = t.closest<HTMLElement>('.fs-stat');
      if (stat?.dataset.st) { c.go('posts', `status/${stat.dataset.st}`); return; }
      const post = t.closest<HTMLElement>('[data-post]');
      if (post?.dataset.post) c.go('posts', post.dataset.post);
    });
    r.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      const row = (e.target as HTMLElement).closest<HTMLElement>('.fs-row[data-post]');
      if (!row?.dataset.post) return;
      e.preventDefault();
      c.go('posts', row.dataset.post);
    });

    const hero = q(r, '.fs-home-hero');
    let depth = 0;
    hero.addEventListener('dragenter', (e) => { if (!e.dataTransfer?.types.includes('Files')) return; e.preventDefault(); depth += 1; setClass(hero, 'is-drag-over', true); });
    hero.addEventListener('dragover', (e) => { if (e.dataTransfer?.types.includes('Files')) e.preventDefault(); });
    hero.addEventListener('dragleave', () => { depth = Math.max(0, depth - 1); if (!depth) setClass(hero, 'is-drag-over', false); });
    hero.addEventListener('drop', (e) => {
      e.preventDefault();
      depth = 0;
      setClass(hero, 'is-drag-over', false);
      const files = Array.from(e.dataTransfer?.files ?? []);
      if (!files.length) return;
      if (c.commands.get('import') && c.commands.run('import', { files })) return;
      c.toast('Importing files arrives with the next step of FormSocial.');
    });

    c.on('post', () => { later('pipeline', () => void loadPipeline()); later('recent', () => void loadRecent()); });
    c.on('review', () => later('review', () => void loadReview(null)));
    c.on('job', () => later('jobs', () => void loadJobs()));
    c.on('take', () => later('credits', () => void loadCredits()));
    loadAll();
  };

  return {
    id: 'home',
    title: 'Home',
    icon: 'home',
    nav: { order: -1000 },
    mount,
    show() {
      visible = true;
      if (root && ctx) setText(q(root, '.fs-page-title'), greeting(ctx.user.name));
      if (dirty) loadAll();
    },
    hide() { visible = false; },
    reload() { loadAll(); },
  };
}
