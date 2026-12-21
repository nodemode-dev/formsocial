export const DOCK_KEY = 'formsocial.dock';
export const TOUR_AGAIN = 'formsocial:dock-tour';
const ASKED_KEY = 'formsocial.dockTourAsked';

const read = (): Record<string, unknown> => {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(DOCK_KEY) ?? 'null');
    return v && typeof v === 'object' ? v as Record<string, unknown> : {};
  } catch { return {}; }
};

export function setDockTourSeen(on: boolean): void {
  const { seen: _old, ...rest } = read();
  try {
    localStorage.setItem(DOCK_KEY, JSON.stringify(on ? { ...rest, seen: true } : rest));
    if (on) localStorage.removeItem(ASKED_KEY); else localStorage.setItem(ASKED_KEY, '1');
  } catch { return; }
}

export function dockTourAsked(): boolean {
  try { return localStorage.getItem(ASKED_KEY) === '1'; } catch { return false; }
}
