import { desktopShell } from '../kit/dom';
import { toast } from '../kit/toast';

export interface EntryStatus { outcome: string; appimage: boolean; enabled: boolean; path: string }

let asked: Promise<EntryStatus | null> | null = null;
let known: EntryStatus | null | undefined;

export function entryStatus(): Promise<EntryStatus | null> {
  asked ??= (async () => {
    const shell = desktopShell();
    let out: EntryStatus | null = null;
    if (shell) {
      try { out = await shell.invoke<EntryStatus>('desktop_entry_status'); } catch { out = null; }
    }
    known = out;
    return out;
  })();
  return asked;
}

export const entryKnown = (): EntryStatus | null | undefined => known;

export async function setEntry(on: boolean): Promise<boolean> {
  const shell = desktopShell();
  if (!shell) return false;
  try {
    await shell.invoke('desktop_entry_set', { on });
    if (known) known = { ...known, enabled: on };
    return true;
  } catch {
    return false;
  }
}

export function noticeEntry(): void {
  void entryStatus().then((s) => {
    if (s?.outcome !== 'added') return;
    toast('FormSocial was added to your applications menu. You can remove it now or turn this off at any time in Settings.', 'info', {
      label: 'Remove',
      run: () => {
        void setEntry(false).then((ok) => toast(ok ? 'FormSocial was removed from your applications menu. Settings, General can add it again.' : 'FormSocial could not remove its applications menu entry. Try again from Settings, General.', ok ? 'info' : 'error'));
      },
    });
  });
}
