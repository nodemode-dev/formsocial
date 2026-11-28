import { api, ApiError } from '../../api/client';
import type { Account, Post } from '../../api/types';

export interface Field { name: string; label: string; help: string; secret: boolean; filled_by: string }
export interface StepKind { kind: string; title: string; help: string; fields: Field[] }
export interface TriggerKind { kind: string; title: string; help: string; fields: Field[] }
export interface Step { id: string; kind: string; name: string; with: Record<string, string>; needs: string[]; on_fail: string }
export interface Graph { trigger: Record<string, string>; if: Record<string, string>; steps: Step[] }
export interface Recipe { id: string; name: string; description: string; trigger_kind: string; graph: Graph; enabled: boolean; builtin: boolean; rev: number; updated_at: number }
export interface RunStep { id: string; run_id: string; position: number; step_id: string; kind: string; status: string; input: string; output: string; error: string; attempts: number; started_at: number; finished_at: number }
export interface Run { id: string; recipe_id: string; post_id: string; trigger: string; status: string; started_at: number; finished_at: number; steps?: RunStep[] }
export interface Problem { step: string; message: string }
export interface Connector { platform: string; name: string; mode: string }
export interface Person { id: string; name: string; display: string; role: string }
export interface HookOut { id: string; name: string; url: string; events: string[]; enabled: boolean; failures: number; secret_set: boolean; created_at: number }
export interface HookIn { id: string; name: string; kind: string; enabled: boolean; secret_set: boolean; url: string; last_seen_at: number; created_at: number }
export interface Delivery { id: string; hook_id: string; direction: string; event: string; state: string; attempts: number; status_code: number; error: string; payload: string; created_at: number; next_at: number }
export interface HookEvent { name: string; help: string; example: unknown }

const R = '/api/recipes';
const H = '/api/hooks';
const enc = encodeURIComponent;

export const recipesApi = {
  list: () => api.get<{ recipes: Recipe[] }>(R).then((o) => o.recipes),
  get: (id: string) => api.get<{ recipe: Recipe }>(`${R}/${enc(id)}`).then((o) => o.recipe),
  create: (body: Record<string, unknown>) => api.post<{ recipe: Recipe }>(R, body).then((o) => o.recipe),
  save: (r: Recipe) => api.put<{ recipe: Recipe }>(`${R}/${enc(r.id)}`, { rev: r.rev, name: r.name, description: r.description, trigger_kind: r.trigger_kind, graph: r.graph as unknown as Record<string, unknown>, enabled: r.enabled }).then((o) => o.recipe),
  remove: (id: string) => api.del<{ ok: boolean; deleted: boolean; recipe?: Recipe; message?: string }>(`${R}/${enc(id)}`),
  setOn: (id: string, on: boolean) => api.post<{ recipe: Recipe }>(`${R}/${enc(id)}/${on ? 'enable' : 'disable'}`).then((o) => o.recipe),
  reset: (id: string) => api.post<{ recipe: Recipe }>(`${R}/${enc(id)}/reset`).then((o) => o.recipe),
  run: (id: string, postId: string) => api.post<{ run: Run }>(`${R}/${enc(id)}/run`, postId ? { post_id: postId } : {}).then((o) => o.run),
  runs: (recipeId = '', limit = 50) => api.get<{ runs: Run[] }>(`${R}/runs?limit=${limit}${recipeId ? `&recipe_id=${enc(recipeId)}` : ''}`).then((o) => o.runs),
  oneRun: (id: string) => api.get<{ run: Run }>(`${R}/runs/${enc(id)}`).then((o) => o.run),
  log: async (id: string): Promise<string> => {
    const res = await fetch(`${R}/runs/${enc(id)}/log`, { credentials: 'same-origin' });
    if (!res.ok) throw new Error('The run log could not be read. Try again.');
    return res.text();
  },
  cancel: (id: string) => api.post<{ run: Run }>(`${R}/runs/${enc(id)}/cancel`).then((o) => o.run),
  retry: (runId: string, stepId: string) => api.post<{ run: Run }>(`${R}/runs/${enc(runId)}/steps/${enc(stepId)}/retry`).then((o) => o.run),
  kinds: () => api.get<{ step_kinds: StepKind[] }>(`${R}/step-kinds`).then((o) => o.step_kinds),
  triggers: () => api.get<{ triggers: TriggerKind[] }>(`${R}/triggers`).then((o) => o.triggers),
  validate: (trigger_kind: string, graph: Graph) => api.post<{ ok: boolean; problems: Problem[] }>(`${R}/validate`, { trigger_kind, graph: graph as unknown as Record<string, unknown> }),
};

export const hooksApi = {
  events: () => api.get<{ events: HookEvent[] }>(`${H}/events`).then((o) => o.events),
  outList: () => api.get<{ hooks: HookOut[] }>(`${H}/out`).then((o) => o.hooks),
  outCreate: (body: { name: string; url: string; events: string[]; enabled: boolean }) => api.post<{ hook: HookOut; secret: string }>(`${H}/out`, body),
  outPatch: (id: string, body: Record<string, unknown>) => api.patch<{ hook: HookOut }>(`${H}/out/${enc(id)}`, body).then((o) => o.hook),
  outDelete: (id: string) => api.del(`${H}/out/${enc(id)}`),
  outSecret: (id: string, body: Record<string, unknown>) => api.put<{ hook: HookOut; secret?: string }>(`${H}/out/${enc(id)}/secret`, body),
  outTest: (id: string) => api.post<{ delivery: Delivery }>(`${H}/out/${enc(id)}/test`).then((o) => o.delivery),
  outDeliveries: (id: string) => api.get<{ deliveries: Delivery[] }>(`${H}/out/${enc(id)}/deliveries?limit=30`).then((o) => o.deliveries),
  redeliver: (id: string) => api.post<{ delivery: Delivery }>(`${H}/deliveries/${enc(id)}/redeliver`).then((o) => o.delivery),
  inList: () => api.get<{ hooks: HookIn[] }>(`${H}/in`).then((o) => o.hooks),
  inCreate: (body: { name: string; kind: string; enabled: boolean }) => api.post<{ hook: HookIn; secret: string }>(`${H}/in`, body),
  inPatch: (id: string, body: Record<string, unknown>) => api.patch<{ hook: HookIn }>(`${H}/in/${enc(id)}`, body).then((o) => o.hook),
  inDelete: (id: string) => api.del(`${H}/in/${enc(id)}`),
  inSecret: (id: string, body: Record<string, unknown>) => api.put<{ hook: HookIn; secret?: string }>(`${H}/in/${enc(id)}/secret`, body),
  inDeliveries: (id: string) => api.get<{ deliveries: Delivery[] }>(`${H}/in/${enc(id)}/deliveries?limit=30`).then((o) => o.deliveries),
};

export const otherApi = {
  connectors: () => api.get<{ connectors: Connector[] }>('/api/publish/connectors').then((o) => o.connectors),
  people: () => api.get<{ users: Person[] }>('/api/auth/users').then((o) => o.users),
  accounts: () => api.get<{ accounts: Account[] }>('/api/accounts').then((o) => o.accounts),
  posts: (status: string) => api.get<{ posts: Post[] }>(`/api/posts?status=${status}&limit=200`).then((o) => o.posts),
  settings: () => api.get<{ values: Record<string, string> }>('/api/settings').then((o) => o.values),
  setSetting: (k: string, v: string) => api.put<{ values: Record<string, string> }>('/api/settings', { values: { [k]: v } }).then((o) => o.values),
};

export function errText(e: unknown, fallback = 'That did not work. Try again.'): string {
  const m = (e instanceof ApiError || e instanceof Error ? e.message : '').trim();
  if (!m) return fallback;
  const s = m.charAt(0).toUpperCase() + m.slice(1);
  return /[.!?]$/.test(s) ? s : s + '.';
}

export const errCode = (e: unknown): string => (e instanceof ApiError ? e.code : '');

export function parseJson<T>(s: string): T | null {
  if (!s) return null;
  try { return JSON.parse(s) as T; } catch { return null; }
}

export function ago(ms: number): string {
  if (!ms) return '';
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 45) return 'just now';
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  return new Date(ms).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
}

export function took(a: number, b: number): string {
  if (!a) return '';
  const ms = (b || Date.now()) - a;
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60000) return `${(ms / 1000).toFixed(1)} s`;
  return `${Math.floor(ms / 60000)} min ${Math.round((ms % 60000) / 1000)} s`;
}

export const KIND_ICON: Record<string, string> = {
  render: 'film', publish: 'publish', webhook: 'link', set_status: 'flag', wait_hook: 'inbox', wait_minutes: 'clock',
  request_review: 'review', export_review: 'download', draft_post: 'edit', note: 'comment',
};
export const TRIGGER_ICON: Record<string, string> = { 'post.approved': 'approve', 'publish.time': 'calendar', 'hook.received': 'inbox', manual: 'play', 'review.requested': 'review' };

export const STEP_STATE: Record<string, string> = { pending: 'Waiting', running: 'Running', done: 'Done', failed: 'Failed', skipped: 'Skipped' };
export const RUN_STATE: Record<string, string> = { running: 'Running', waiting: 'Waiting', done: 'Done', failed: 'Failed', cancelled: 'Cancelled' };
export const RUN_BADGE: Record<string, string> = { running: 'running', waiting: 'queued', done: 'done', failed: 'failed', cancelled: 'cancelled', pending: 'draft', skipped: 'archived' };

const POST_NEEDED = new Set(['render', 'publish', 'set_status', 'request_review', 'export_review']);
export const needsPost = (g: Graph): boolean => !g.steps.some((s) => s.kind === 'draft_post') && g.steps.some((s) => POST_NEEDED.has(s.kind));

export function triggerWords(r: Recipe, triggers: TriggerKind[]): string {
  const t = triggers.find((x) => x.kind === r.trigger_kind);
  let s = t?.title ?? r.trigger_kind;
  const o = r.graph.trigger ?? {};
  const bits = [o.hook_kind ? `${o.hook_kind} hook` : '', o.event ? `event ${o.event}` : ''].filter(Boolean);
  if (bits.length) s += ` (${bits.join(', ')})`;
  const conds = Object.keys(r.graph.if ?? {}).length;
  if (conds) s += `, if ${conds} condition${conds > 1 ? 's hold' : ' holds'}`;
  return s;
}

export function runTrigger(run: Run): { kind: string; payload: Record<string, unknown> } {
  return parseJson<{ kind: string; payload: Record<string, unknown> }>(run.trigger) ?? { kind: '', payload: {} };
}

export function cloneGraph(g: Graph): Graph {
  return { trigger: { ...(g.trigger ?? {}) }, if: { ...(g.if ?? {}) }, steps: (g.steps ?? []).map((s) => ({ ...s, with: { ...(s.with ?? {}) }, needs: [...(s.needs ?? [])] })) };
}

export function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text).then(() => true, () => fallbackCopy(text));
  return Promise.resolve(fallbackCopy(text));
}

function fallbackCopy(text: string): boolean {
  const t = document.createElement('textarea');
  t.value = text;
  t.style.position = 'fixed';
  t.style.opacity = '0';
  document.body.append(t);
  t.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch { ok = false; }
  t.remove();
  return ok;
}

export const OUTPUT_KEYS: Record<string, string[]> = {
  render: ['jobs', 'rendered', 'job_ids'],
  publish: ['published', 'handoff', 'pending', 'failed', 'platforms', 'notes', 'dry_run'],
  webhook: ['delivery_id', 'status_code', 'state'],
  set_status: ['status', 'from', 'note'],
  wait_hook: ['hook_id', 'hook_name', 'hook_kind', 'event'],
  wait_minutes: ['waited_minutes'],
  request_review: ['review_id', 'reviewer_id', 'state'],
  export_review: ['markdown', 'bytes', 'truncated'],
  draft_post: ['post_id', 'title'],
  note: ['text'],
};

export const TRIGGER_KEYS: Record<string, string[]> = {
  'review.requested': ['reviewer_id', 'note', 'review_id'],
  'hook.received': ['hook_id', 'hook_name', 'event'],
  'post.approved': [],
  'publish.time': [],
  manual: [],
};

export const POST_KEYS = ['id', 'title', 'caption', 'app_id', 'series', 'status', 'publish_at'];
