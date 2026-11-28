import { api } from '../../api/client';
import { ROUTES, type Account, type PlatformSpec, type Post, type PostStatus, type Variant } from '../../api/types';

export const PUB = '/api/publish';
export const OAUTH = '/api/oauth';

export const ORDER = ['x', 'youtube', 'discord', 'instagram', 'threads', 'reddit', 'tiktok', 'bluesky'];
export const NAMES: Record<string, string> = { x: 'X', youtube: 'YouTube', discord: 'Discord', instagram: 'Instagram', threads: 'Threads', reddit: 'Reddit', tiktok: 'TikTok', bluesky: 'Bluesky' };
export const BRAND: Record<string, { handle: string; url: string }> = {
  x: { handle: '@nodemode_ai', url: 'https://x.com/nodemode_ai' },
  youtube: { handle: '@GetFormAI', url: 'https://www.youtube.com/@GetFormAI' },
  discord: { handle: 'discord.gg/uXqSJevSd', url: 'https://discord.gg/uXqSJevSd' },
  instagram: { handle: 'nodemode.ai', url: 'https://www.instagram.com/nodemode.ai/' },
  threads: { handle: '@nodemode.ai', url: 'https://www.threads.com/@nodemode.ai' },
  reddit: { handle: 'r/FormAI', url: 'https://www.reddit.com/r/FormAI/' },
  tiktok: { handle: '@nodemode_ai', url: 'https://www.tiktok.com/@nodemode_ai' },
  bluesky: { handle: '', url: '' },
};

export interface MetaField { key: string; label: string; help: string; options?: Array<{ v: string; t: string }> }
export const META: Record<string, MetaField[]> = {
  x: [{ key: 'mode', label: 'How to post', help: 'Compose is free: X opens with the text filled in and you press Post. API posts for you and costs credits.', options: [{ v: 'compose', t: 'Compose (free, by hand)' }, { v: 'api', t: 'API (paid, posts for you)' }] }],
  youtube: [
    { key: 'privacy', label: 'Who can see uploads', help: 'Private is used when this is empty.', options: [{ v: 'private', t: 'Private' }, { v: 'unlisted', t: 'Unlisted' }, { v: 'public', t: 'Public' }] },
    { key: 'category_id', label: 'Category number', help: 'A YouTube category number, for example 28 for Science and Technology. Leave it empty to let YouTube choose.' },
  ],
  reddit: [
    { key: 'subreddit', label: 'Subreddit', help: 'Where posts go, without r/. FormAI is used when this is empty.' },
    { key: 'flair_id', label: 'Flair id', help: 'Only if the subreddit asks for flair. At most 36 characters.' },
    { key: 'clip_link', label: 'Link to the clip in text posts', help: 'Reddit cannot take an uploaded clip from FormSocial. When this is on, a text post gets a public link to the clip that stops working after 30 days. It needs the public address set in Settings.', options: [{ v: 'on', t: 'On' }] },
  ],
  bluesky: [{ key: 'service', label: 'Service address', help: 'Only for a Bluesky host other than https://bsky.social.' }],
};

export interface Field { name: string; label: string; help: string; secret: boolean; filled_by: string }
export interface Connector {
  platform: string; name: string; mode: string; aspects: string[]; media: string[]; needs_media: boolean; needs_public_url: boolean;
  oauth: boolean; fields: Field[]; setup: string; unverified: string[];
}
export interface LinkStatus { available: boolean; public_url: string; message: string }
export interface PlanAsset { id: string; name: string; kind: string; aspect: string; is_render: boolean; has_audio: boolean; source_asset_id: string }
export interface PlanItem {
  variant_id: string; platform: string; label: string; status: Variant['status']; connector: Connector | null; connector_name: string;
  account: Account | null; account_note: string; asset: PlanAsset | null; asset_note: string; count: number; limit: number; ready: boolean; problems: string[];
}
export interface Plan { post_id: string; post_status: PostStatus; dry_run: boolean; public_url: boolean; variants: PlanItem[] }
export interface Handoff { open_url: string; copy_text: string; asset_id: string; steps: string }
export interface Publication {
  id: string; post_id: string; variant_id: string; account_id: string; platform: string; asset_id: string;
  state: 'queued' | 'running' | 'published' | 'pending' | 'handoff' | 'failed'; remote_id: string; remote_url: string;
  note: string; error: string; dry_run: boolean; handoff?: Handoff; job_id: string; run_id: string; created_by: string; created_at: number; finished_at: number;
}
export interface CheckResult { account: Account; ok: boolean; handle: string; message: string }
export interface AccountList { accounts: Account[]; credential_set: Record<string, boolean> }

export const enc = encodeURIComponent;

export const load = {
  connectors: () => api.get<{ connectors: Connector[] }>(`${PUB}/connectors`).then((r) => r.connectors),
  links: () => api.get<LinkStatus>(`${PUB}/links/status`),
  accounts: () => api.get<AccountList>(ROUTES.accounts),
  platforms: () => api.get<{ platforms: PlatformSpec[] }>(`${ROUTES.posts}/platforms`).then((r) => r.platforms),
  plan: (postId: string) => api.get<Plan>(`${PUB}/posts/${enc(postId)}/plan`),
  publications: (postId: string) => api.get<{ publications: Publication[] }>(`${PUB}/posts/${enc(postId)}`).then((r) => r.publications),
  publication: (id: string) => api.get<Publication>(`${PUB}/publications/${enc(id)}`),
  post: (id: string) => api.get<Post>(`${ROUTES.posts}/${enc(id)}`),
  settings: () => api.get<{ values: Record<string, string> }>(ROUTES.settings).then((r) => r.values),
  async queue(): Promise<Post[]> {
    const [a, s] = await Promise.all(['approved', 'scheduled'].map((st) => api.get<{ posts: Post[] }>(`${ROUTES.posts}?status=${st}&with=variants,assets&limit=200`)));
    return [...(s?.posts ?? []), ...(a?.posts ?? [])];
  },
  recentPublications: (limit: number) => api.get<{ publications: Publication[] }>(`${PUB}/publications?limit=${limit}`).then((r) => r.publications),
};

export const act = {
  publishVariant: (id: string, dryRun: boolean) => api.post<{ id: string }>(`${PUB}/variants/${enc(id)}`, dryRun ? { dry_run: true } : {}),
  publishPost: (id: string) => api.post<{ jobs: Array<{ id: string }>; skipped: string[] }>(`${PUB}/posts/${enc(id)}`, {}),
  check: (id: string) => api.post<CheckResult>(`${PUB}/accounts/${enc(id)}/check`),
  posted: (id: string, url: string) => api.post<Publication>(`${PUB}/publications/${enc(id)}/posted`, { url }),
  checkAgain: (id: string) => api.post<Publication>(`${PUB}/publications/${enc(id)}/check`),
  oauth: (id: string) => api.post<{ url: string; redirect_uri: string }>(`${OAUTH}/${enc(id)}/start`),
  addAccount: (body: { platform: string; handle: string; label: string; meta: Record<string, string> }) => api.post<{ account: Account }>(ROUTES.accounts, body),
  editAccount: (id: string, body: { handle: string; label: string; meta: Record<string, string> }) => api.patch<{ account: Account }>(`${ROUTES.accounts}/${enc(id)}`, body),
  credential: (id: string, body: Record<string, string>) => api.put<{ account: Account }>(`${ROUTES.accounts}/${enc(id)}/credential`, body),
  removeAccount: (id: string) => api.del(`${ROUTES.accounts}/${enc(id)}`),
  variant: (postId: string, v: Variant, patch: Partial<Variant>) => api.put<Variant>(`${ROUTES.posts}/${enc(postId)}/variants/${enc(v.id)}`, { rev: v.rev, ...patch }),
  dryRunSetting: (on: boolean) => api.put(ROUTES.settings, { values: { 'publish.dry_run': on ? 'on' : 'off' } }),
};

export const PUB_LABEL: Record<Publication['state'], string> = { queued: 'Queued', running: 'Posting', published: 'Published', pending: 'Still processing', handoff: 'Post by hand', failed: 'Failed' };
export const PUB_ST: Record<Publication['state'], string> = { queued: 'queued', running: 'running', published: 'published', pending: 'scheduled', handoff: 'changes', failed: 'failed' };
export const ACCOUNT_LABEL: Record<Account['state'], string> = { unchecked: 'Not checked', ok: 'Working', expired: 'Signed out', failed: 'Check failed' };

export const nameOfPlatform = (id: string): string => NAMES[id] ?? id;
export const short = (s: string, n = 80): string => { const t = s.replace(/\s+/g, ' ').trim(); return t.length > n ? `${t.slice(0, n)}...` : t; };
export const handleOf = (a: Account | null | undefined): string => a ? (a.handle || a.label || 'unnamed account') : 'no account';
export const isHandoffMode = (c: Connector | null | undefined, a: Account | null | undefined): boolean =>
  !!c && (c.platform === 'tiktok' || (c.platform === 'x' && (a?.meta?.mode ?? '') !== 'api') || c.mode.startsWith('hand-off'));

export function modeText(c: Connector): string {
  if (c.mode === 'api') return `FormSocial posts to ${c.name} for you.`;
  if (c.mode.startsWith('hand-off')) return `You post on ${c.name} by hand. FormSocial prepares the text and the clip.`;
  return c.mode;
}
