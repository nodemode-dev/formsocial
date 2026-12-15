import type { Commands } from '../kit/commands';
import { desktopShell } from '../kit/dom';
import type { MenuDef, MenuItem } from '../kit/menu';
import { titlebarMode } from './caption';

interface NativeItem { id?: string; label?: string; accel?: string; enabled?: boolean; checked?: boolean; sep?: boolean; items?: NativeItem[] }

export function accelerator(combo: string | undefined): string | undefined {
  if (!combo) return undefined;
  const names: Record<string, string> = { Mod: 'CmdOrCtrl', Alt: 'Alt', Shift: 'Shift', Ctrl: 'Ctrl', Enter: 'Enter', Escape: 'Escape', Up: 'Up', Down: 'Down', Left: 'Left', Right: 'Right', Space: 'Space', Tab: 'Tab', Delete: 'Delete', Backspace: 'Backspace' };
  const out: string[] = [];
  for (const p of combo.split('+')) {
    if (names[p]) out.push(names[p] as string);
    else if (/^[A-Za-z0-9]$/.test(p)) out.push(p.toUpperCase());
    else if (/^[=\-[\]/,.;'`\\]$/.test(p)) out.push(p);
    else return undefined;
  }
  return out.join('+');
}

export function syncNativeMenus(commands: Commands, defs: () => MenuDef[], fallback: (id: string) => string | undefined): void {
  const shell = desktopShell();
  if (!shell || titlebarMode() !== 'mac') return;
  const item = (it: MenuItem): NativeItem | null => {
    if (it === '-') return { sep: true };
    if (typeof it === 'object') return { label: it.label, items: it.items.map(item).filter((x): x is NativeItem => x !== null) };
    const cmd = commands.get(it);
    if (!cmd) {
      const label = fallback(it);
      return label ? { id: it, label, enabled: false } : null;
    }
    const accel = accelerator(cmd.keys?.[0]);
    return { id: it, label: commands.label(cmd), enabled: commands.enabled(cmd), ...(cmd.checked ? { checked: cmd.checked() } : {}), ...(accel ? { accel } : {}) };
  };
  let last = '';
  let timer = 0;
  const send = (): void => {
    timer = 0;
    const menus = defs().map((d) => ({ label: d.label, items: (typeof d.items === 'function' ? d.items() : d.items).map(item).filter((x): x is NativeItem => x !== null) }));
    const raw = JSON.stringify(menus);
    if (raw === last) return;
    last = raw;
    void shell.invoke('native_menu_set', { menus }).catch(() => { last = ''; });
  };
  const later = (): void => { if (!timer) timer = window.setTimeout(send, 150); };
  for (const ev of ['pointerup', 'keyup', 'focusin', 'hashchange'] as const) window.addEventListener(ev, later, { passive: true });
  commands.onChange = ((prev) => () => { prev?.(); later(); })(commands.onChange);
  send();
}
