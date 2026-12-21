import { api, ApiError } from '../../api/client';
import { ROUTES } from '../../api/types';
import { el, q, setClass, setText } from '../../ui/kit/dom';

export const grp = (label: string): HTMLElement => {
  const g = el('<section class="fs-prefs-group"><h3 class="fs-prefs-label"></h3></section>');
  setText(q(g, 'h3'), label);
  return g;
};

export const row = (label: string, control: HTMLElement | string, cls = ''): HTMLElement => {
  const r = el(`<div class="fs-field${cls ? ' ' + cls : ''}"><span></span></div>`);
  setText(q(r, 'span'), label);
  if (typeof control === 'string') r.append(el(control)); else r.append(control);
  return r;
};

export const note = (text: string, cls = ''): HTMLElement => { const p = el(`<p class="fs-note fs-prefs-note${cls ? ' ' + cls : ''}"></p>`); setText(p, text); return p; };

export const value = (text: string, mono = true): HTMLElement => { const s = el(`<span class="fs-prefs-value${mono ? ' fs-mono' : ''}"></span>`); setText(s, text); return s; };

export const say = (p: HTMLElement, text: string, bad = false): void => { setText(p, text); setClass(p, 'is-error', bad); };

export function errText(e: unknown, fallback = 'That did not work. Try again.'): string {
  const m = e instanceof ApiError ? e.message : e instanceof Error ? e.message : '';
  const t = m.trim();
  if (!t) return fallback;
  const s = t.charAt(0).toUpperCase() + t.slice(1);
  return /[.!?]$/.test(s) ? s : s + '.';
}

export interface SettingsOut { values: Record<string, string>; secrets: Record<string, boolean>; secrets_last4?: Record<string, string> }
export interface EnvItem { name: string; help: string; set: boolean; secret: boolean; value?: string }

export const settingsApi = {
  read: () => api.get<SettingsOut>(ROUTES.settings),
  write: (values: Record<string, string>) => api.put<{ values: Record<string, string> }>(ROUTES.settings, { values }),
  env: () => api.get<{ items: EnvItem[] }>(`${ROUTES.settings}/environment`).then((o) => o.items),
};

export const ownerOnly = 'Only the owner can change this.';
