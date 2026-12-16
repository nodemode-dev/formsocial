import { desktopShell, el, setClass, setHidden, setTitle } from '../kit/dom';
import { icon } from '../kit/icons';

export type TitlebarMode = 'own' | 'desktop' | 'mac' | 'menus' | '';

export const titlebarMode = (): TitlebarMode => {
  const m = document.documentElement.dataset.titlebar;
  return m === 'own' || m === 'desktop' || m === 'mac' || m === 'menus' ? m : '';
};

export const offersDesktopTitlebar = (): boolean => !!desktopShell() && /Linux/.test(navigator.platform) && !/Android/.test(navigator.userAgent);

const EDGES = ['North', 'South', 'East', 'West', 'NorthEast', 'NorthWest', 'SouthEast', 'SouthWest'] as const;

const win = (cmd: string, args: Record<string, unknown> = {}): Promise<unknown> => {
  const shell = desktopShell();
  return shell ? shell.invoke(`plugin:window|${cmd}`, { label: 'main', ...args }).catch(() => undefined) : Promise.resolve(undefined);
};

export function mountCaption(header: HTMLElement, empty: (t: EventTarget | null) => boolean): void {
  const box = el(`<div class="fs-caption" hidden>
  <button class="fs-caption-btn" type="button" data-cap="min" aria-label="Minimize" title="Minimize">${icon('capMin', 16)}</button>
  <button class="fs-caption-btn" type="button" data-cap="max" aria-label="Maximize" title="Maximize">${icon('capMax', 16)}</button>
  <button class="fs-caption-btn is-close" type="button" data-cap="close" aria-label="Close" title="Close">${icon('close', 16)}</button>
</div>`);
  const edges = el(`<div class="fs-edges" aria-hidden="true" hidden>${EDGES.map((d) => `<div class="fs-edge" data-dir="${d}"></div>`).join('')}</div>`);
  header.append(box);
  document.body.append(edges);
  const max = box.querySelector<HTMLButtonElement>('[data-cap="max"]') as HTMLButtonElement;
  let on = false;
  const look = async (): Promise<void> => {
    const now = (await win('is_maximized')) === true;
    const label = now ? 'Restore' : 'Maximize';
    setTitle(max, label);
    max.setAttribute('aria-label', label);
    setClass(max, 'is-max', now);
  };
  const sync = (): void => {
    on = titlebarMode() === 'own';
    setHidden(box, !on);
    setHidden(edges, !on);
    if (on) void look();
  };
  box.addEventListener('click', (e) => {
    const b = (e.target as Element).closest<HTMLElement>('[data-cap]');
    const cap = b?.dataset.cap;
    if (cap === 'min') void win('minimize');
    else if (cap === 'max') void win('toggle_maximize').then(look);
    else if (cap === 'close') void win('close');
  });
  edges.addEventListener('pointerdown', (e) => {
    const dir = (e.target as HTMLElement).dataset.dir;
    if (on && e.button === 0 && dir) { e.preventDefault(); void win('start_resize_dragging', { value: dir }); }
  });
  header.addEventListener('pointerdown', (e) => { if (on && e.button === 0 && e.detail === 1 && empty(e.target)) void win('start_dragging'); });
  header.addEventListener('dblclick', (e) => { if (on && empty(e.target)) void win('toggle_maximize').then(look); });
  window.addEventListener('resize', () => { if (on) void look(); });
  new MutationObserver(sync).observe(document.documentElement, { attributes: true, attributeFilter: ['data-titlebar'] });
  sync();
}

export async function setDesktopTitlebar(desktop: boolean): Promise<boolean> {
  const shell = desktopShell();
  if (!shell) return titlebarMode() === 'desktop';
  try {
    const said = await shell.invoke<{ desktop: boolean }>('titlebar_set', { desktop });
    document.documentElement.dataset.titlebar = said.desktop ? 'desktop' : 'own';
    return said.desktop;
  } catch {
    return titlebarMode() === 'desktop';
  }
}
