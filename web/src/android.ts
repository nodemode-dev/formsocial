export interface FormPlatform { os: string; form: 'desktop' | 'tablet' | 'phone' }

interface Bridge {
  termuxState(token: string): void;
  termuxAllow(token: string): void;
  termuxCheck(token: string): void;
  termuxRun(token: string, program: string): void;
  openAuth(token: string, url: string): void;
  saveText(token: string, name: string, mime: string, text: string): void;
  saveUrl(token: string, path: string, name: string, mime: string): void;
}

interface Incoming { batch: string; end?: boolean; id?: string; name?: string; mime?: string; size?: number }

type Win = Window & {
  __FORM_PLATFORM__?: FormPlatform;
  FormsocialAndroid?: Bridge;
  __formsocialAndroidDone?: (token: string, label: string) => void;
  __formsocialQ?: Incoming[];
  __formsocialDrain?: () => void;
};
const w = window as Win;

export function platform(): FormPlatform | null {
  const p = w.__FORM_PLATFORM__;
  return p && p.os === 'android' ? p : null;
}

export const onAndroid = (): boolean => platform() !== null;

export function markForm(): void {
  const paint = (): void => {
    const p = platform();
    const root = document.documentElement;
    if (!p) return;
    if (root.dataset.os !== 'android') root.dataset.os = 'android';
    if (root.dataset.form !== p.form) root.dataset.form = p.form;
  };
  paint();
  window.addEventListener('form-platform', paint);
}

const pending = new Map<string, (label: string) => void>();
let seq = 0;

w.__formsocialAndroidDone = (token, label) => {
  const done = pending.get(token);
  pending.delete(token);
  done?.(label);
};

function call(start: (b: Bridge, token: string) => void): Promise<string> {
  const b = w.FormsocialAndroid;
  if (!b) return Promise.resolve('');
  const token = `t${++seq}`;
  return new Promise((resolve) => {
    pending.set(token, resolve);
    start(b, token);
  });
}

export async function termuxState(): Promise<{ installed: boolean; permission: boolean }> {
  const said = await call((b, token) => b.termuxState(token));
  try {
    const raw = JSON.parse(said || '{}') as { installed?: boolean; permission?: boolean };
    return { installed: raw.installed === true, permission: raw.permission === true };
  } catch {
    return { installed: false, permission: false };
  }
}

export const termuxAllow = (): Promise<boolean> => call((b, token) => b.termuxAllow(token)).then((said) => said === 'yes');

export async function termuxCheck(): Promise<{ ok: boolean; found: string[] }> {
  const said = await call((b, token) => b.termuxCheck(token));
  try {
    const raw = JSON.parse(said) as { ok?: boolean; found?: string[] };
    return { ok: raw.ok === true, found: Array.isArray(raw.found) ? raw.found : [] };
  } catch {
    return { ok: false, found: [] };
  }
}

export const termuxRun = (program: string): Promise<boolean> => call((b, token) => b.termuxRun(token, program)).then((said) => said === 'ok');

export const openAuth = (url: string): Promise<boolean> => call((b, token) => b.openAuth(token, url)).then((said) => said === 'ok');

export const saveTextFile = (name: string, mime: string, text: string): Promise<boolean> => call((b, token) => b.saveText(token, name, mime, text)).then((said) => said === 'ok');

export const saveUrlFile = (path: string, name: string, mime = ''): Promise<boolean> => call((b, token) => b.saveUrl(token, path, name, mime)).then((said) => said === 'ok');

export function acceptIncoming(open: (files: File[]) => void, failed: (name: string) => void): void {
  const held = new Map<string, Array<Promise<File | null>>>();
  w.__formsocialDrain = () => {
    const queue = w.__formsocialQ ?? [];
    for (let f = queue.shift(); f; f = queue.shift()) {
      const got = held.get(f.batch) ?? [];
      if (f.end) {
        held.delete(f.batch);
        void Promise.all(got).then((files) => {
          const ready = files.filter((x): x is File => x !== null);
          if (ready.length) open(ready);
        });
        continue;
      }
      const name = f.name ?? 'Shared file';
      const mime = f.mime || 'application/octet-stream';
      got.push(fetch(`/__android/incoming/${encodeURIComponent(f.id ?? '')}`, { credentials: 'same-origin' })
        .then((res) => (res.ok ? res.blob() : Promise.reject(new Error(String(res.status)))))
        .then((blob) => new File([blob], name, { type: mime }))
        .catch(() => { failed(name); return null; }));
      held.set(f.batch, got);
    }
  };
  w.__formsocialDrain();
}
