import { api } from '../../api/client';
import { ROUTES } from '../../api/types';
import { TOUR_AGAIN } from '../../dock-tour';
import { brandMark } from '../kit/brand';
import { comboOf } from '../kit/commands';
import { Dialog } from '../kit/dialogs';
import { el, q, setChecked, setClass, setHidden, setText } from '../kit/dom';
import { icon } from '../kit/icons';
import { DEFAULT_ACCENT, DEFAULT_THEME, THEMES, readChoice, setAccent, setIntensity, setTheme, themeSwatchesHtml } from '../kit/themes';
import { UI_SCALE_EVENT, UI_SCALE_MAX, UI_SCALE_MIN, UI_SCALE_PRESETS, readScale, rootZoom, setScale } from '../kit/ui-scale';
import type { PrefsSection } from './api';
import { offersDesktopTitlebar, setDesktopTitlebar, titlebarMode } from './caption';
import { entryKnown, entryStatus, setEntry, type EntryStatus } from './desktop-entry';

const ACCENTS = ['#4aa3ff', '#f97316','#ef4444', '#ec4899', '#a855f7', '#6366f1', '#3b82f6', '#14b8a6', '#22c55e', '#eab308'];
const RAIL_KEY = 'formsocial.prefs.rail';
const SPOT_KEY = 'formsocial.prefs.spot';
export const OPEN_KEY = 'formsocial.open';

interface Slot { def: PrefsSection; card: HTMLElement; body: HTMLElement; tab: HTMLButtonElement; mounted: boolean; placeholder: boolean }
interface EnvItem { name: string; help: string; set: boolean; secret: boolean; value?: string }
interface About { version?: string; licence?: string; notice?: string }

export interface PrefsHooks {
  confirm(title: string, text: string, okLabel?: string, danger?: boolean): Promise<boolean>;
  toast(text: string, kind?: 'info' | 'error'): void;
}

const grp = (label: string): HTMLElement => {
  const g = el('<section class="fs-prefs-group"><h3 class="fs-prefs-label"></h3></section>');
  setText(q(g, 'h3'), label);
  return g;
};

const row = (label: string, control: HTMLElement | string, cls = ''): HTMLElement => {
  const r = el(`<div class="fs-field${cls ? ' ' + cls : ''}"><span></span></div>`);
  setText(q(r, 'span'), label);
  if (typeof control === 'string') r.append(el(control)); else r.append(control);
  return r;
};

const note = (text: string): HTMLElement => { const p = el('<p class="fs-note fs-prefs-note"></p>'); setText(p, text); return p; };

const value = (text: string, mono = true): HTMLElement => { const s = el(`<span class="fs-prefs-value${mono ? ' fs-mono' : ''}"></span>`); setText(s, text); return s; };

let aboutCache: Promise<About> | null = null;
export function about(): Promise<About> {
  aboutCache ??= api.get<About>('/api/about').catch(() => { aboutCache = null; return {}; });
  return aboutCache;
}

export class Prefs extends Dialog {
  private readonly nav = el('<div class="fs-prefs-nav" role="tablist" aria-label="Settings sections" aria-orientation="vertical"></div>');
  private readonly pages = el('<div class="fs-prefs-pages"></div>');
  private readonly slots = new Map<string, Slot>();
  private readonly rail: HTMLElement;
  private readonly port: HTMLElement;
  private readonly shade: SVGPathElement;
  private readonly line: SVGPathElement;
  private current = '';
  private spyRaf = 0;
  private wireRaf = 0;
  private spyMuted = 0;
  private wireD = '';
  private portY = -1;
  private offset = { x: 0, y: 0 };
  private kept = { x: 0, y: 0 };

  constructor(private readonly hooks: PrefsHooks) {
    super('Settings', 560);
    this.frame.classList.add('fs-prefs-dlg');
    const head = q(this.frame, '.fs-dialog-head');
    head.prepend(el(`<span class="fs-prefs-headicon">${icon('settings', 16)}</span>`));
    this.body.classList.add('fs-prefs');
    this.body.append(this.pages);
    this.button('Done', 'primary', () => this.close());

    const fold = el<HTMLButtonElement>(`<button class="fs-prefs-fold" type="button">${icon('fold', 16)}</button>`);
    const setFold = (collapsed: boolean): void => {
      setClass(this.frame, 'is-rail-collapsed', collapsed);
      fold.title = collapsed ? 'Show section names' : 'Hide section names';
      fold.setAttribute('aria-label', fold.title);
      fold.setAttribute('aria-expanded', String(!collapsed));
    };
    let collapsed = false;
    try { collapsed = localStorage.getItem(RAIL_KEY) === 'collapsed'; } catch { collapsed = false; }
    setFold(collapsed);
    fold.addEventListener('click', () => {
      const next = !this.frame.classList.contains('is-rail-collapsed');
      setFold(next);
      try { localStorage.setItem(RAIL_KEY, next ? 'collapsed' : 'open'); } catch { return; }
      this.queueWire();
    });
    this.rail = el('<div class="fs-prefs-rail"></div>');
    this.rail.append(this.nav, fold);
    const wire = el('<svg class="fs-prefs-wire" aria-hidden="true"><path class="fs-prefs-wire-shade"></path><path class="fs-prefs-wire-line"></path></svg>');
    this.port = el('<span class="fs-prefs-port" aria-hidden="true"></span>');
    this.frame.append(this.rail, wire, this.port);
    this.shade = q<SVGPathElement>(wire, '.fs-prefs-wire-shade');
    this.line = q<SVGPathElement>(wire, '.fs-prefs-wire-line');
    new ResizeObserver(() => this.queueWire()).observe(this.frame);
    this.pages.addEventListener('scroll', () => { this.queueSpy(); this.queueWire(); }, { passive: true });
    window.addEventListener('resize', () => { this.moveFrame(this.offset.x, this.offset.y); this.queueWire(); });
    this.nav.addEventListener('keydown', (e) => {
      if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
      const tabs = Array.from(this.nav.children) as HTMLElement[];
      const at = tabs.indexOf(document.activeElement as HTMLElement);
      const to = e.key === 'ArrowDown' ? at + 1 : e.key === 'ArrowUp' ? at - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? -1 : NaN;
      const next = tabs[(to + tabs.length) % tabs.length];
      if (at < 0 || !next) return;
      e.preventDefault();
      this.showSection(next.dataset.section ?? '', 'smooth');
      next.focus({ preventScroll: true });
    });
    this.scrim.addEventListener('keydown', (e) => { if (comboOf(e) === 'Mod+,') { e.preventDefault(); this.close(); } });
    document.addEventListener(TOUR_AGAIN, () => this.close());
    this.bindMove(head);

    this.add({ id: 'general', title: 'General', icon: 'sliders', order: 10, mount: (r) => this.general(r) });
    this.add({ id: 'appearance', title: 'Appearance', icon: 'palette', order: 20, mount: (r) => this.appearance(r) });
    for (const [id, title, ic, order] of [['elevenlabs', 'ElevenLabs', 'waveform', 30], ['accounts', 'Accounts', 'users', 40], ['agents', 'Agents', 'agent', 50], ['people', 'People', 'user', 60]] as const) {
      this.add({ id, title, icon: ic, order, mount: (r) => r.append(grp(title), note(`${title} settings arrive with the next step of FormSocial.`)) }, true);
    }
    this.add({ id: 'about', title: 'About', icon: 'info', order: 90, mount: (r) => this.aboutSection(r) });
  }

  add(def: PrefsSection, placeholder = false): void {
    const had = this.slots.get(def.id);
    if (had) {
      if (!had.placeholder && placeholder) return;
      had.def = def;
      had.placeholder = placeholder;
      setText(q(had.card, '.fs-prefs-seclabel'), def.title);
      setText(q(had.tab, '.fs-prefs-tablabel'), def.title);
      if (had.mounted) { had.body.replaceChildren(); had.mounted = false; if (this.isOpen) this.mountSlot(had); }
      return;
    }
    const tab = el<HTMLButtonElement>(`<button class="fs-prefs-railtab" type="button" role="tab" aria-selected="false"><span class="fs-prefs-tabicon">${icon(def.icon, 18)}</span><span class="fs-prefs-tablabel"></span></button>`);
    setText(q(tab, '.fs-prefs-tablabel'), def.title);
    tab.title = def.title;
    tab.dataset.section = def.id;
    tab.dataset.order = String(def.order);
    const card = el(`<section class="fs-prefs-sec" role="tabpanel"><button class="fs-prefs-sechead" type="button" aria-expanded="true"><span class="fs-prefs-secicon">${icon(def.icon, 16)}</span><span class="fs-prefs-seclabel"></span><span class="fs-prefs-chev">${icon('chevronDown', 16)}</span></button><div class="fs-prefs-secbody"></div></section>`);
    setText(q(card, '.fs-prefs-seclabel'), def.title);
    card.dataset.order = String(def.order);
    card.id = `fs-prefs-${def.id}`;
    tab.setAttribute('aria-controls', card.id);
    const slot: Slot = { def, card, body: q(card, '.fs-prefs-secbody'), tab, mounted: false, placeholder };
    tab.addEventListener('click', () => this.showSection(def.id, 'smooth'));
    q(card, '.fs-prefs-sechead').addEventListener('click', () => this.fold(def.id));
    const before = (list: HTMLElement): Element | null => Array.from(list.children).find((n) => Number((n as HTMLElement).dataset.order) > def.order) ?? null;
    this.nav.insertBefore(tab, before(this.nav));
    this.pages.insertBefore(card, before(this.pages));
    this.slots.set(def.id, slot);
    if (this.isOpen) this.mountSlot(slot);
  }

  show(section?: string): void {
    for (const s of this.slots.values()) this.mountSlot(s);
    const first = this.nav.firstElementChild as HTMLElement | null;
    const want = section && this.slots.has(section) ? section : this.current || first?.dataset.section || 'general';
    this.open(this.slots.get(want)?.tab ?? null);
    this.moveFrame(this.kept.x, this.kept.y);
    this.markSection(want);
    this.slots.get(want)?.def.show?.();
    if (section) this.scrollTo(want, 'auto');
    this.queueWire();
  }

  private bindMove(head: HTMLElement): void {
    try {
      const s = JSON.parse(localStorage.getItem(SPOT_KEY) ?? '{}') as { x?: unknown; y?: unknown };
      if (typeof s.x === 'number' && typeof s.y === 'number') this.kept = { x: s.x, y: s.y };
    } catch { this.kept = { x: 0, y: 0 }; }
    head.addEventListener('pointerdown', (e) => {
      if (e.button !== 0 || (e.target instanceof Element && e.target.closest('button, input, label'))) return;
      const at = { ...this.offset }, sx = e.clientX, sy = e.clientY;
      head.setPointerCapture(e.pointerId);
      const z = rootZoom();
      const move = (ev: PointerEvent): void => this.moveFrame(at.x + (ev.clientX - sx) / z, at.y + (ev.clientY - sy) / z);
      const up = (): void => {
        head.removeEventListener('pointermove', move);
        head.removeEventListener('pointerup', up);
        head.removeEventListener('pointercancel', up);
        this.kept = { ...this.offset };
        try { localStorage.setItem(SPOT_KEY, JSON.stringify(this.kept)); } catch { return; }
      };
      head.addEventListener('pointermove', move);
      head.addEventListener('pointerup', up);
      head.addEventListener('pointercancel', up);
    });
  }

  private moveFrame(x: number, y: number): void {
    const was = this.offset, r = this.frame.getBoundingClientRect(), z = rootZoom();
    if (!r.width) return;
    const left = r.left / z - was.x, top = r.top / z - was.y;
    const nx = Math.min(Math.max(x, 48 - r.width / z - left), window.innerWidth / z - 48 - left);
    const ny = Math.min(Math.max(y, -top), window.innerHeight / z - 44 - top);
    this.offset = { x: nx, y: ny };
    this.frame.style.translate = nx || ny ? `${nx}px ${ny}px` : '';
  }

  private mountSlot(s: Slot): void {
    if (s.mounted) return;
    s.mounted = true;
    try { s.def.mount(s.body); } catch { s.body.append(note('This section could not be shown. Reload the page and try again.')); }
  }

  private showSection(id: string, behavior: ScrollBehavior): void {
    if (!this.slots.has(id)) return;
    this.markSection(id);
    this.scrollTo(id, behavior);
  }

  private markSection(id: string): void {
    if (this.current === id) return;
    this.current = id;
    for (const [n, s] of this.slots) {
      setClass(s.card, 'is-current', n === id);
      setClass(s.tab, 'is-active', n === id);
      s.tab.setAttribute('aria-selected', String(n === id));
      s.tab.tabIndex = n === id ? 0 : -1;
    }
    this.queueWire();
  }

  private scrollTo(id: string, behavior: ScrollBehavior): void {
    const s = this.slots.get(id);
    if (!s) return;
    if (s.card.classList.contains('is-folded')) this.fold(id);
    const top = s.card.getBoundingClientRect().top - this.pages.getBoundingClientRect().top + this.pages.scrollTop - 12;
    this.spyMuted = performance.now() + 700;
    this.pages.scrollTo({ top, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : behavior });
  }

  private fold(id: string): void {
    const s = this.slots.get(id);
    if (!s) return;
    const folded = !s.card.classList.contains('is-folded');
    setClass(s.card, 'is-folded', folded);
    setHidden(s.body, folded);
    q(s.card, '.fs-prefs-sechead').setAttribute('aria-expanded', String(!folded));
    this.queueWire();
    this.queueSpy();
  }

  private queueSpy(): void {
    if (this.spyRaf) return;
    this.spyRaf = requestAnimationFrame(() => {
      this.spyRaf = 0;
      const pages = this.pages;
      if (!pages.clientHeight || performance.now() < this.spyMuted) return;
      const edge = pages.getBoundingClientRect().top + 24;
      const cards = Array.from(pages.children) as HTMLElement[];
      let best = '', bestD = Infinity;
      if (pages.scrollHeight > pages.clientHeight + 4 && pages.scrollTop + pages.clientHeight >= pages.scrollHeight - 2) best = cards[cards.length - 1]?.id.replace('fs-prefs-', '') ?? '';
      else for (const c of cards) {
        const top = c.getBoundingClientRect().top, d = top <= edge ? edge - top : top - edge + 100000;
        if (d < bestD) { bestD = d; best = c.id.replace('fs-prefs-', ''); }
      }
      if (best) this.markSection(best);
    });
  }

  private queueWire(): void {
    if (this.wireRaf) return;
    this.wireRaf = requestAnimationFrame(() => { this.wireRaf = 0; this.drawWire(); });
  }

  private drawWire(): void {
    if (!this.isOpen) return;
    const F = this.frame.getBoundingClientRect();
    const tab = this.nav.querySelector<HTMLElement>('.fs-prefs-railtab.is-active');
    const head = this.frame.querySelector<HTMLElement>('.fs-dialog-head');
    if (!F.width || !tab || !head || !this.rail.offsetWidth) return;
    const N = this.nav.getBoundingClientRect();
    let T = tab.getBoundingClientRect();
    if (T.top < N.top || T.bottom > N.bottom) {
      this.nav.scrollTop += T.top < N.top ? T.top - N.top - 6 : T.bottom - N.bottom + 6;
      T = tab.getBoundingClientRect();
    }
    const R = this.rail.getBoundingClientRect(), H = head.getBoundingClientRect();
    const portY = Math.round(H.bottom - F.top), sx = Math.round(T.right - F.left), ty = Math.round(T.top - F.top + T.height / 2);
    const rr = R.right - F.left, trunk = Math.round(rr - rr * 0.45), dy = portY - ty, r = 10, dir = dy > 0 ? 1 : -1;
    const d = Math.abs(dy) < 2 * r ? `M ${sx} ${ty} H ${trunk} V ${portY} H -7` : `M ${sx} ${ty} H ${trunk - r} a ${r} ${r} 0 0 ${dir > 0 ? 1 : 0} ${r} ${dir * r} V ${portY - dir * r} a ${r} ${r} 0 0 ${dir > 0 ? 0 : 1} ${r} ${dir * r} H -7`;
    if (d !== this.wireD) { this.wireD = d; this.shade.setAttribute('d', d); this.line.setAttribute('d', d); }
    if (portY !== this.portY) { this.portY = portY; this.port.style.transform = `translateY(${portY}px)`; }
  }

  private general(root: HTMLElement): void {
    const opens = grp('When FormSocial opens');
    const seg = el('<div class="fs-seg is-quiet" role="group" aria-label="When FormSocial opens"><button type="button" data-v="home">Home</button><button type="button" data-v="last">Where I left off</button></div>');
    const mark = (): void => {
      let v = 'home';
      try { v = localStorage.getItem(OPEN_KEY) === 'last' ? 'last' : 'home'; } catch { v = 'home'; }
      for (const b of Array.from(seg.children) as HTMLElement[]) { setClass(b, 'is-on', b.dataset.v === v); b.setAttribute('aria-pressed', String(b.dataset.v === v)); }
    };
    seg.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('button');
      if (!b?.dataset.v) return;
      try { localStorage.setItem(OPEN_KEY, b.dataset.v); } catch { return; }
      mark();
    });
    mark();
    opens.append(row('Show', seg), note('Where I left off opens the last screen you used on this computer.'));

    const server = grp('Server');
    const addr = value(location.host);
    const data = value('Reading...');
    const ver = value('Reading...');
    server.append(row('Address', addr), row('Data folder', data), row('Version', ver), note('These come from the server. Change them with the FORMSOCIAL_ADDR and FORMSOCIAL_DATA settings when you start it.'));
    api.get<{ items: EnvItem[] }>(ROUTES.settings + '/environment').then((out) => {
      const find = (n: string): EnvItem | undefined => out.items.find((i) => i.name === n);
      const a = find('FORMSOCIAL_ADDR'), d = find('FORMSOCIAL_DATA');
      setText(addr, a?.value || location.host);
      setText(data, d?.value || 'data (next to the program, the default)');
    }).catch(() => setText(data, 'Not known: the server did not answer.'));
    void about().then((a) => setText(ver, a.version ?? 'Not known'));

    const menu = grp('Applications menu');
    const entry = el<HTMLInputElement>('<input class="fs-switch" type="checkbox" aria-label="Add to the applications menu (AppImage)">');
    menu.append(row('Add to the applications menu (AppImage)', entry), note('FormSocial adds itself, with its icon, to your desktop\'s applications menu when it runs as an AppImage. Turn this off to remove it.'));
    const showEntry = (s: EntryStatus | null | undefined): void => { setHidden(menu, !s?.appimage); setChecked(entry, !!s?.enabled); };
    showEntry(entryKnown());
    if (entryKnown() === undefined) void entryStatus().then(showEntry);
    entry.addEventListener('change', () => {
      const on = entry.checked;
      void setEntry(on).then((ok) => { if (!ok) { setChecked(entry, !on); this.hooks.toast('FormSocial could not change its applications menu entry. Try again.', 'error'); } });
    });

    const bar = grp('Titlebar');
    const useDesktop = el<HTMLInputElement>('<input class="fs-switch" type="checkbox" aria-label="Use the desktop\'s titlebar">');
    bar.append(row("Use the desktop's titlebar", useDesktop), note('On, your desktop draws the window\'s titlebar and FormSocial\'s menus sit in their own row under it. Off, FormSocial draws one titlebar with the menus and the window buttons, the same on every Linux desktop.'));
    setHidden(bar, !offersDesktopTitlebar());
    setChecked(useDesktop, titlebarMode() === 'desktop');
    useDesktop.addEventListener('change', () => { void setDesktopTitlebar(useDesktop.checked).then((now) => setChecked(useDesktop, now)); });

    const reset = grp('Reset');
    const btn = el<HTMLButtonElement>('<button class="fs-btn fs-btn-danger" type="button">Reset Settings on This Computer...</button>');
    btn.addEventListener('click', () => {
      void this.hooks.confirm('Reset settings on this computer?', 'The theme, the accent, the layout and the open tabs go back to how FormSocial comes. Posts, audio and accounts on the server are kept. FormSocial reloads.', 'Reset', true).then((ok) => {
        if (!ok) return;
        try {
          const drop: string[] = [];
          for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); if (k?.startsWith('formsocial.')) drop.push(k); }
          for (const k of drop) localStorage.removeItem(k);
        } catch { this.hooks.toast('The browser did not allow clearing the saved settings.', 'error'); return; }
        setTheme(DEFAULT_THEME);
        setAccent(DEFAULT_ACCENT);
        setIntensity(1);
        window.setTimeout(() => location.reload(), 500);
      });
    });
    reset.append(row('Everything kept in this browser for FormSocial', btn, 'fs-prefs-run'));
    root.append(opens, server, menu, bar, reset);
  }

  private appearance(root: HTMLElement): void {
    const c = readChoice();
    const themes = grp('Theme');
    const grid = el(`<div class="nm-theme-grid" role="group" aria-label="Theme">${themeSwatchesHtml(c.theme, c.accentColor)}</div>`);
    const name = el('<div class="fs-note fs-prefs-themename"></div>');
    const holder = el('<div></div>');
    holder.append(grid, name);
    const mode = el('<div class="fs-seg is-quiet" role="group" aria-label="Light or dark"><button type="button" data-v="dark">Dark</button><button type="button" data-v="light">Light</button></div>');
    themes.append(row('Theme', holder, 'is-top'), row('Light or dark', mode));

    const accents = grp('Accent');
    const sw = el(`<div class="fs-prefs-accents" role="group" aria-label="Accent colour">${ACCENTS.map((a) => `<button class="fs-swatch" type="button" data-accent="${a}" style="--swatch:${a}" aria-label="Accent ${a}" title="${a}"></button>`).join('')}<label class="fs-prefs-color" title="Pick any colour">${icon('palette', 14)}<input type="color" aria-label="Pick any accent colour"></label></div>`);
    const color = q<HTMLInputElement>(sw, 'input');
    const slider = el<HTMLInputElement>('<input class="fs-slider" type="range" min="0" max="1.5" step="0.05" aria-label="Accent strength">');
    const readout = el('<span class="fs-prefs-readout fs-mono"></span>');
    const strength = el('<div class="fs-prefs-slide"></div>');
    strength.append(slider, readout);
    accents.append(row('Accent', sw), row('Strength', strength));

    const size = grp('Interface size');
    const presets = el(`<div class="fs-seg is-quiet" role="group" aria-label="Interface size">${UI_SCALE_PRESETS.map((p) => `<button type="button" data-scale="${p}">${Math.round(p * 100)}%</button>`).join('')}</div>`);
    const custom = el<HTMLInputElement>(`<input class="fs-input fs-prefs-scale fs-mono" type="number" min="${UI_SCALE_MIN * 100}" max="${UI_SCALE_MAX * 100}" step="5" aria-label="Interface size in percent">`);
    const customBox = el('<div class="fs-prefs-slide"><span class="fs-prefs-readout">%</span></div>');
    customBox.prepend(custom);
    size.append(row('Size', presets), row('Custom', customBox), note('Makes everything in the window larger or smaller, from 50 to 200%. Ctrl or Cmd with plus, minus and 0 do the same, and the View menu has Zoom In, Zoom Out and Actual Size.'));
    const markScale = (): void => {
      const now = readScale();
      for (const b of Array.from(presets.children) as HTMLElement[]) { const on = Number(b.dataset.scale) === now; setClass(b, 'is-on', on); b.setAttribute('aria-pressed', String(on)); }
      const pct = String(Math.round(now * 100));
      if (document.activeElement !== custom && custom.value !== pct) custom.value = pct;
    };
    presets.addEventListener('click', (e) => { const b = (e.target as HTMLElement).closest<HTMLElement>('[data-scale]'); if (b?.dataset.scale) void setScale(Number(b.dataset.scale)); });
    custom.addEventListener('change', () => { const v = Number(custom.value); if (Number.isFinite(v) && custom.value !== '') void setScale(v / 100); else markScale(); });
    custom.addEventListener('blur', markScale);
    document.addEventListener(UI_SCALE_EVENT, markScale);
    markScale();

    const preview = grp('Preview');
    preview.append(el(`<div class="fs-prefs-preview" aria-hidden="true"><div class="fs-prefs-pv-bar"><span class="fs-panel-title">Posts</span><span class="fs-badge is-count">12</span></div><div class="fs-prefs-pv-body"><div class="fs-row"><span class="fs-row-avatar">A</span><span class="fs-row-main"><span class="fs-row-title">Launch teaser</span><span class="fs-row-sub">Requested by Ana</span></span><span class="fs-badge" data-st="in_review">In review</span></div><div class="fs-prefs-pv-actions"><span class="fs-btn fs-btn-sm">Request review</span><span class="fs-btn fs-btn-sm fs-btn-primary">Publish</span><span class="fs-seg"><button type="button" tabindex="-1" class="is-on">Draft</button><button type="button" tabindex="-1">Final</button></span></div></div></div>`),
      note('Theme and accent are shared with the other Form apps in this browser. The owner\'s choice is also kept on the server, so it comes back when FormSocial runs on another address.'));

    const sync = (): void => {
      const now = readChoice();
      for (const b of Array.from(grid.children) as HTMLElement[]) {
        const id = b.dataset.themeId ?? '';
        const on = id === now.theme;
        setClass(b, 'is-active', on);
        b.setAttribute('aria-pressed', String(on));
        b.style.borderColor = on ? now.accentColor : (THEMES[id]?.vars['--border-color'] ?? '');
      }
      setText(name, THEMES[now.theme]?.label ?? '');
      const light = !!THEMES[now.theme]?.light;
      for (const b of Array.from(mode.children) as HTMLElement[]) { const on = (b.dataset.v === 'light') === light; setClass(b, 'is-on', on); b.setAttribute('aria-pressed', String(on)); }
      for (const b of Array.from(sw.querySelectorAll<HTMLElement>('[data-accent]'))) setClass(b, 'is-chosen', b.dataset.accent?.toLowerCase() === now.accentColor.toLowerCase());
      if (color.value.toLowerCase() !== now.accentColor.toLowerCase() && /^#[0-9a-f]{6}$/i.test(now.accentColor)) color.value = now.accentColor;
      const k = now.intensity ?? 1;
      if (document.activeElement !== slider) slider.value = String(k);
      setText(readout, k.toFixed(2));
    };
    grid.addEventListener('click', (e) => { const b = (e.target as HTMLElement).closest<HTMLElement>('[data-theme-id]'); if (b?.dataset.themeId) setTheme(b.dataset.themeId); });
    mode.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('button');
      const light = !!THEMES[readChoice().theme]?.light;
      if (b?.dataset.v === 'light' && !light) setTheme('light');
      if (b?.dataset.v === 'dark' && light) setTheme(DEFAULT_THEME);
    });
    sw.addEventListener('click', (e) => { const b = (e.target as HTMLElement).closest<HTMLElement>('[data-accent]'); if (b?.dataset.accent) setAccent(b.dataset.accent); });
    color.addEventListener('input', () => setAccent(color.value));
    slider.addEventListener('input', () => { setIntensity(Number(slider.value)); setText(readout, Number(slider.value).toFixed(2)); });
    document.addEventListener('nm:ui-settings-changed', sync);
    sync();
    root.append(themes, accents, size, preview);
  }

  private aboutSection(root: HTMLElement): void {
    const head = el(`<div class="fs-prefs-about">${brandMark(36)}<div class="fs-prefs-about-text"><span class="fs-prefs-about-name">FormSocial</span><span class="fs-prefs-about-ver fs-mono">Reading the version...</span></div></div>`);
    const g = grp('About');
    const notice = el('<pre class="fs-about-notice" hidden></pre>');
    g.append(head, note('Copyright (C) 2026 NodeAgentc, Inc. · Licence GPL-3.0-only. Parts come from the Form family design system under Apache-2.0 and MIT, and the Inter and JetBrains Mono fonts under the SIL Open Font Licence 1.1.'), notice);
    void about().then((a) => {
      setText(q(head, '.fs-prefs-about-ver'), a.version ? `Version ${a.version}` : 'Version not known');
      if (a.notice) { setText(notice, a.notice); notice.hidden = false; }
    });
    root.append(g);
  }
}
