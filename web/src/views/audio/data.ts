import { api, ApiError } from '../../api/client';
import { ROUTES, type Asset, type Beat, type Job, type Mix, type Model, type Post, type Render, type Script, type Subscription, type Take, type Voice } from '../../api/types';

export interface SpeechStatus { configured: boolean; subscription: Subscription | null; error: string }
export interface Usage { today: number; month: number; kinds: Array<{ kind: string; today: number; month: number }>; day_start: number; month_start: number }
export interface RenderRow extends Render { command?: string }
export interface Tooling { ready: boolean; ffmpeg: string; ffprobe: string; message: string }

export const errText = (e: unknown, fallback = 'That did not work. Try again.'): string => {
  if (e instanceof ApiError) return sentence(e.message);
  if (e instanceof Error && e.message) return sentence(e.message);
  return fallback;
};

export const errCode = (e: unknown): string => (e instanceof ApiError ? e.code : '');

export function sentence(s: string): string {
  const t = s.trim();
  if (!t) return t;
  const first = t.charAt(0).toUpperCase() + t.slice(1);
  return /[.!?]$/.test(first) ? first : first + '.';
}

export const secs = (ms: number, digits = 1): string => `${(ms / 1000).toFixed(digits)} s`;
export const range = (a: number, b: number): string => `${(a / 1000).toFixed(1)}-${(b / 1000).toFixed(1)}`;

export function ago(ms: number): string {
  if (!ms) return '';
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  return new Date(ms).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

export const spokenLine = (line: string): boolean => {
  const t = line.trim();
  return t !== '' && !/^\(no vo\)$/i.test(t);
};

export const chars = (s: string): number => [...s.trim()].length;

export const fileUrl = (assetId: string): string => `${ROUTES.media}/${encodeURIComponent(assetId)}/file`;

export function spokenSpan(t: Take): { s: number; e: number } {
  const a = t.alignment ?? [];
  let s = -1;
  let e = -1;
  for (const c of a) {
    if (s < 0 && /[\p{L}\p{N}]/u.test(c.c)) s = c.s;
    if (c.c.trim()) e = c.e;
  }
  if (s < 0 || e < 0) return { s: 0, e: t.duration_ms };
  return { s, e };
}

export const spokenMs = (t: Take): number => {
  if (t.window_ms > 0 && t.overrun_ms > 0) return t.window_ms + t.overrun_ms;
  const sp = spokenSpan(t);
  return Math.round(sp.e - sp.s);
};

export const STATUS_LABEL: Record<Script['status'], string> = { proposed: 'Draft', approved: 'Approved', voiced: 'Voiced', rendered: 'Rendered' };
export const STATUS_BADGE: Record<Script['status'], string> = { proposed: 'draft', approved: 'approved', voiced: 'ready', rendered: 'published' };

export const sortedBeats = (s: Script): Beat[] => [...s.beats].sort((a, b) => a.position - b.position);

export const scriptBody = (s: Script, beats?: Beat[]): Record<string, unknown> => {
  const out: Record<string, unknown> = { id: s.id, post_id: s.post_id, seq: s.seq, number: s.number, title: s.title, length_ms: s.length_ms, full_read: s.full_read, voice_id: s.voice_id, model_id: s.model_id, status: s.status, rev: s.rev };
  if (beats) out.beats = beats;
  return out;
};

export const load = {
  scripts: () => api.get<{ scripts: Script[] }>(ROUTES.scripts).then((o) => o.scripts),
  script: (id: string) => api.get<Script>(`${ROUTES.scripts}/${encodeURIComponent(id)}`),
  saveScript: (s: Script, beats?: Beat[]) => api.put<Script>(`${ROUTES.scripts}/${encodeURIComponent(s.id)}`, scriptBody(s, beats)),
  setStatus: (id: string, status: Script['status']) => api.put<Script>(`${ROUTES.scripts}/${encodeURIComponent(id)}/status`, { status }),
  post: (id: string) => api.get<Post>(`${ROUTES.posts}/${encodeURIComponent(id)}`),
  takes: (q: string) => api.get<{ takes: Take[] }>(`${ROUTES.voice}/takes?${q}`).then((o) => o.takes),
  voices: (refresh = false) => api.get<{ voices: Voice[] }>(`${ROUTES.speech}/voices${refresh ? '?refresh=1' : ''}`).then((o) => o.voices),
  models: () => api.get<{ models: Model[] }>(`${ROUTES.speech}/models`).then((o) => o.models),
  modelList: () => api.get<{ models: Model[]; source: string; error?: string }>(`${ROUTES.speech}/models`),
  estimate: (scriptId: string, voiceId: string, modelId: string) => api.get<{ characters: number; beats: number; credits_left: number; credits_known?: boolean; voice_id: string; voice_name: string; model_id: string; can_run: boolean; problems: string[] }>(`${ROUTES.voice}/scripts/${encodeURIComponent(scriptId)}/estimate?voice_id=${encodeURIComponent(voiceId)}&model_id=${encodeURIComponent(modelId)}`),
  status: () => api.get<SpeechStatus>(`${ROUTES.speech}/status`),
  usage: () => api.get<Usage>(`${ROUTES.voice}/usage`),
  favourite: (id: string, favourite: boolean) => api.post<Voice>(`${ROUTES.speech}/voices/${encodeURIComponent(id)}/favourite`, { favourite }),
  mix: (postId: string) => api.get<Mix>(`${ROUTES.render}/posts/${encodeURIComponent(postId)}/mix`),
  saveMix: (m: Mix) => api.put<Mix>(`${ROUTES.render}/posts/${encodeURIComponent(m.post_id)}/mix`, { ...m }),
  renders: (postId: string) => api.get<{ renders: RenderRow[] }>(`${ROUTES.render}/posts/${encodeURIComponent(postId)}`).then((o) => o.renders),
  renderAll: (postId: string) => api.post<{ jobs: Job[]; error: string }>(`${ROUTES.render}/posts/${encodeURIComponent(postId)}`),
  renderOne: (postId: string, assetId: string) => api.post<Job>(`${ROUTES.render}/posts/${encodeURIComponent(postId)}/assets/${encodeURIComponent(assetId)}`),
  fmc: (postId: string, assetId: string) => api.post<{ path: string }>(`${ROUTES.render}/posts/${encodeURIComponent(postId)}/assets/${encodeURIComponent(assetId)}/fmc`),
  tooling: () => api.get<Tooling>(`${ROUTES.render}/tooling`),
  jobs: () => api.get<{ jobs: Job[] }>(ROUTES.jobs).then((o) => o.jobs),
};

export const clipsOf = (p: Post | null): Asset[] => (p?.assets ?? []).filter((a) => a.kind === 'video');

export function parseJson<T>(s: string): T | null {
  if (!s) return null;
  try { return JSON.parse(s) as T; } catch { return null; }
}
