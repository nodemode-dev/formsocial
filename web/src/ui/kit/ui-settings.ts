import { api } from '../../api/client';
import { ROUTES } from '../../api/types';
import { APPEARANCE, STORAGE_KEY, applyTheme, readChoice, type ThemeChoice } from './themes';

const NAME = 'ui.theme';
let timer = 0;
let pending: string | null = null;
let canWrite = true;

interface SettingsOut { values?: Record<string, string> }

function current(): string {
  const c = readChoice();
  return JSON.stringify({ theme: c.theme, accentColor: c.accentColor, intensity: c.intensity ?? 1, appearance: APPEARANCE });
}

function flush(keepalive = false): void {
  window.clearTimeout(timer);
  if (pending === null || !canWrite) return;
  const body = { values: { [NAME]: pending } };
  pending = null;
  if (keepalive) {
    void fetch(ROUTES.settings, { method: 'PUT', credentials: 'same-origin', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body), keepalive: true }).catch(() => undefined);
    return;
  }
  void api.put(ROUTES.settings, body).catch((err: unknown) => {
    const status = (err as { status?: number }).status;
    if (status === 403 || status === 400 || status === 404) canWrite = false;
  });
}

function queue(): void {
  pending = current();
  window.clearTimeout(timer);
  timer = window.setTimeout(() => flush(), 400);
}

export async function syncUiSettings(): Promise<void> {
  let stored = '';
  try {
    const out = await api.get<SettingsOut>(ROUTES.settings);
    stored = out.values?.[NAME] ?? '';
  } catch {
    stored = '';
  }
  let hasLocal = false;
  try { hasLocal = localStorage.getItem(STORAGE_KEY) !== null; } catch { hasLocal = false; }
  if (stored && stored !== current() && !hasLocal) {
    try {
      const parsed = JSON.parse(stored) as Partial<ThemeChoice>;
      if (typeof parsed.theme === 'string' && typeof parsed.accentColor === 'string') {
        const raw = localStorage.getItem(STORAGE_KEY);
        const merged = { ...(raw ? (JSON.parse(raw) as object) : {}), ...parsed, appearance: APPEARANCE };
        localStorage.setItem(STORAGE_KEY, JSON.stringify(merged));
        applyTheme();
      }
    } catch {
      stored = '';
    }
  } else {
    applyTheme();
  }
  if (!stored) queue();
  document.addEventListener('nm:ui-settings-changed', queue);
  window.addEventListener('pagehide', () => flush(true));
}
