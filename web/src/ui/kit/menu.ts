import { el, isMac, q, setClass, setDisabled, setText } from './dom';
import { icon } from './icons';
import type { Commands } from './commands';
import { anyDialogOpen } from './dialogs';
import { MENU_PAD, MORE_HTML, barFloor, menuCap, showMore } from './menu-fit';
import { rootZoom } from './ui-scale';

export type MenuItem = string | '-' | SubMenu;
export interface SubMenu { label: string; items: MenuItem[] }
export interface MenuDef { label: string; items: MenuItem[] | (() => MenuItem[]) }
export interface MenuOptions { fallback?: (id: string) => string | undefined }

const isSub = (i: MenuItem): i is SubMenu => typeof i === 'object';
const itemsOf = (def: MenuDef): MenuItem[] => (typeof def.items === 'function' ? def.items() : def.items);
const AIM_MS = 260;
const TYPE_MS = 700;
let px = NaN, py = NaN, tracking = false;

function track(): void {
  if (tracking) return;
  tracking = true;
  document.addEventListener('pointermove', (e) => { px = e.clientX; py = e.clientY; }, { capture: true, passive: true });
}

interface Pt { x: number; y: number }

function cameFrom(e: PointerEvent): Pt | null {
  return e.pointerType === 'mouse' && !Number.isNaN(px) ? { x: px, y: py } : null;
}

function within(a: Pt, e: PointerEvent, r: DOMRect): boolean {
  const pad = 8;
  const [b, c]: Pt[] = r.top >= a.y ? [{ x: r.left - pad, y: r.top }, { x: r.right + pad, y: r.top }]
    : r.left >= a.x ? [{ x: r.left, y: r.top - pad }, { x: r.left, y: r.bottom + pad }]
    : r.right <= a.x ? [{ x: r.right, y: r.top - pad }, { x: r.right, y: r.bottom + pad }] : [a, a];
  if (!b || !c) return false;
  const side = (p: Pt, o: Pt): number => (e.clientX - o.x) * (p.y - o.y) - (p.x - o.x) * (e.clientY - o.y);
  const d = [side(a, b), side(b, c), side(c, a)];
  return b !== a && !(d.some((v) => v < 0) && d.some((v) => v > 0));
}

export class PopupMenu {
  readonly panel: HTMLElement;
  private readonly list: HTMLElement;
  private floor = MENU_PAD;
  private typed = '';
  private typedAt = 0;
  private rows: Array<{ id: string; node: HTMLButtonElement }> = [];
  private subs: Array<{ sub: SubMenu; node: HTMLButtonElement; menu: PopupMenu }> = [];
  private key = '';
  private openSub: PopupMenu | null = null;
  private subTop = 0;
  private aim = 0;
  private from: Pt | null = null;
  private returnTo: HTMLElement | null = null;
  onClose: (() => void) | null = null;
  onStep: ((dir: -1 | 1) => void) | null = null;

  constructor(private readonly commands: Commands, private readonly parent: PopupMenu | null = null, standalone = false, private readonly opts: MenuOptions = {}) {
    track();
    this.panel = el(`<div class="fs-menu" role="menu" tabindex="-1" hidden><div class="fs-menu-list" role="none"></div>${MORE_HTML}</div>`);
    this.list = q(this.panel, '.fs-menu-list');
    document.getElementById('overlay-root')?.appendChild(this.panel);
    this.panel.addEventListener('contextmenu', (e) => e.preventDefault());
    this.list.addEventListener('scroll', () => { if (this.list.scrollTop !== this.subTop) this.closeSub(); showMore(this.panel, this.list); }, { passive: true });
    this.panel.addEventListener('keydown', (e) => this.keys(e));
    if (standalone) document.addEventListener('pointerdown', (e) => { if (this.isOpen && !this.contains(e.target as Node)) this.close(); }, true);
  }

  get isOpen(): boolean { return !this.panel.hidden; }

  contains(t: Node): boolean { return this.panel.contains(t) || !!this.openSub?.contains(t); }

  setItems(items: MenuItem[]): void {
    const key = JSON.stringify(items);
    if (key === this.key) return;
    this.key = key;
    this.closeSub();
    for (const s of this.subs) s.menu.panel.remove();
    this.list.textContent = '';
    this.rows = [];
    this.subs = [];
    for (const item of items) {
      if (item === '-') { this.list.appendChild(el('<div class="fs-menu-sep" role="separator"></div>')); continue; }
      if (isSub(item)) {
        const node = el<HTMLButtonElement>(`<button class="fs-menu-item fs-menu-sub" role="menuitem" aria-haspopup="menu" type="button" tabindex="-1"><span class="fs-menu-check"></span><span class="fs-menu-label"></span><span class="fs-menu-keys">${icon('chevronRight', 12)}</span></button>`);
        setText(q(node, '.fs-menu-label'), item.label);
        node.dataset.sub = item.label.toLowerCase();
        const menu = new PopupMenu(this.commands, this, false, this.opts);
        menu.setItems(item.items);
        node.addEventListener('pointerenter', (e) => this.hover(e, node, () => this.showSub(menu, node), true));
        node.addEventListener('pointermove', (e) => this.hover(e, node, () => this.showSub(menu, node), false));
        node.addEventListener('click', () => { this.showSub(menu, node); menu.focusFirst(); });
        this.subs.push({ sub: item, node, menu });
        this.list.appendChild(node);
        continue;
      }
      if (!this.commands.get(item) && !this.opts.fallback?.(item)) continue;
      const node = el<HTMLButtonElement>(`<button class="fs-menu-item" role="menuitem" type="button" tabindex="-1"><span class="fs-menu-check">${icon('check', 14)}</span><span class="fs-menu-label"></span><span class="fs-menu-keys"></span></button>`);
      node.dataset.cmd = item;
      node.addEventListener('pointerenter', (e) => this.hover(e, node, () => this.closeSub(), true));
      node.addEventListener('pointermove', (e) => this.hover(e, node, () => this.closeSub(), false));
      node.addEventListener('click', () => { this.root().close(); this.commands.run(item); });
      this.rows.push({ id: item, node });
      this.list.appendChild(node);
    }
  }

  private root(): PopupMenu { let m: PopupMenu = this; while (m.parent) m = m.parent; return m; }

  private items(): HTMLButtonElement[] {
    return Array.from(this.panel.querySelectorAll<HTMLButtonElement>('.fs-menu-item')).filter((b) => !b.disabled);
  }

  focusFirst(): void { this.items()[0]?.focus(); }

  private keys(e: KeyboardEvent): void {
    const items = this.items();
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    const move = (n: number): void => { const next = items[(n + items.length) % items.length]; next?.focus(); };
    if (e.key === 'ArrowDown') { e.preventDefault(); e.stopPropagation(); move(at + 1); return; }
    if (e.key === 'ArrowUp') { e.preventDefault(); e.stopPropagation(); move(at < 0 ? -1 : at - 1); return; }
    if (e.key === 'Tab') { e.preventDefault(); e.stopPropagation(); this.root().close(); return; }
    if (e.key === 'Home') { e.preventDefault(); move(0); return; }
    if (e.key === 'End') { e.preventDefault(); move(-1); return; }
    if (e.key === 'Escape') {
      e.preventDefault(); e.stopPropagation();
      if (this.parent) { const row = this.parent.subs.find((s) => s.menu === this)?.node; this.close(); row?.focus(); }
      else this.close();
      return;
    }
    if (e.key === 'ArrowRight') {
      const sub = this.subs.find((s) => s.node === document.activeElement);
      e.preventDefault(); e.stopPropagation();
      if (sub) { this.showSub(sub.menu, sub.node); sub.menu.focusFirst(); }
      else this.root().onStep?.(1);
      return;
    }
    if (e.key === 'ArrowLeft') {
      e.preventDefault(); e.stopPropagation();
      if (this.parent) { const row = this.parent.subs.find((s) => s.menu === this)?.node; this.close(); row?.focus(); }
      else this.onStep?.(-1);
      return;
    }
    if (e.key.length !== 1 || !/\S/.test(e.key) || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault(); e.stopPropagation();
    const now = performance.now(), letter = e.key.toLowerCase();
    this.typed = now - this.typedAt < TYPE_MS ? this.typed + letter : letter;
    this.typedAt = now;
    const from = this.typed.length === 1 ? at + 1 : Math.max(0, at);
    for (let k = 0; k < items.length; k++) {
      const n = items[(from + k) % items.length];
      if (n && (q(n, '.fs-menu-label').textContent ?? '').trim().toLowerCase().startsWith(this.typed)) { n.focus(); return; }
    }
  }

  private hover(e: PointerEvent, row: HTMLElement, act: () => void, entered: boolean): void {
    if (entered && !row.matches(':disabled')) row.focus({ preventScroll: true });
    const sub = this.openSub;
    if (!sub?.isOpen) { if (entered) act(); return; }
    if (entered) this.from = cameFrom(e);
    window.clearTimeout(this.aim);
    if (!this.from || !within(this.from, e, sub.panel.getBoundingClientRect())) { act(); return; }
    this.aim = window.setTimeout(() => { if (row.matches(':hover')) act(); }, AIM_MS);
  }

  private showSub(menu: PopupMenu, row: HTMLElement): void {
    if (this.openSub === menu && menu.isOpen) return;
    this.closeSub();
    this.openSub = menu;
    this.subTop = this.list.scrollTop;
    setClass(row, 'is-open', true);
    row.setAttribute('aria-expanded', 'true');
    menu.onClose = () => { setClass(row, 'is-open', false); row.setAttribute('aria-expanded', 'false'); };
    menu.openBeside(row.getBoundingClientRect());
  }

  private closeSub(): void {
    const s = this.openSub;
    this.openSub = null;
    s?.close();
  }

  openAt(x: number, y: number, below = false, focusFirst = false): void {
    if (!this.parent && !this.isOpen) this.returnTo = document.activeElement as HTMLElement | null;
    const z = rootZoom(), wide = window.innerWidth / z, tall = window.innerHeight / z;
    x /= z;
    y /= z;
    this.floor = below ? y : barFloor();
    this.refresh();
    this.panel.style.visibility = 'hidden';
    this.panel.style.maxHeight = `${menuCap(this.floor)}px`;
    this.panel.hidden = false;
    this.list.scrollTop = 0;
    const w = this.panel.offsetWidth, h = this.panel.offsetHeight;
    const fitsRight = below || x + w <= wide - MENU_PAD, fitsBelow = y + h <= tall - MENU_PAD;
    const left = Math.max(MENU_PAD, Math.min(fitsRight ? x : x - w, wide - w - MENU_PAD));
    const top = below ? y : Math.max(this.floor, Math.min(fitsBelow ? y : y - h, tall - h - MENU_PAD));
    this.panel.style.left = `${Math.round(left)}px`;
    this.panel.style.top = `${Math.round(top)}px`;
    showMore(this.panel, this.list, true);
    this.panel.style.visibility = '';
    if (focusFirst) this.focusFirst(); else this.panel.focus({ preventScroll: true });
  }

  openUnder(anchor: HTMLElement, alignRight = false, focusFirst = false): void {
    const r = anchor.getBoundingClientRect();
    this.openAt(alignRight ? r.right : r.left, r.bottom + 4, true, focusFirst);
    if (alignRight) this.panel.style.left = `${Math.round(Math.max(4, r.right / rootZoom() - this.panel.offsetWidth))}px`;
  }

  private openBeside(row: DOMRect): void {
    this.refresh();
    this.panel.style.visibility = 'hidden';
    this.floor = this.root().floor;
    this.panel.style.maxHeight = `${menuCap(this.floor)}px`;
    this.panel.hidden = false;
    this.list.scrollTop = 0;
    const w = this.panel.offsetWidth, h = this.panel.offsetHeight, pad = MENU_PAD;
    const z = rootZoom();
    const right = row.right / z - 2, left = row.left / z - w + 2;
    const x = right + w <= window.innerWidth / z - pad ? right : Math.max(pad, left);
    const y = Math.max(this.floor, Math.min(row.top / z - pad, window.innerHeight / z - h - pad));
    this.panel.style.left = `${Math.round(x)}px`;
    this.panel.style.top = `${Math.round(y)}px`;
    showMore(this.panel, this.list, true);
    this.panel.style.visibility = '';
  }

  private refresh(): void {
    for (const r of this.rows) {
      const cmd = this.commands.get(r.id);
      setText(q(r.node, '.fs-menu-label'), cmd ? this.commands.label(cmd) : this.opts.fallback?.(r.id) ?? r.id);
      setText(q(r.node, '.fs-menu-keys'), cmd ? this.commands.keyLabel(cmd) : '');
      setDisabled(r.node, !cmd || !this.commands.enabled(cmd));
      const on = !!cmd?.checked?.();
      setClass(r.node, 'is-checked', on);
      if (cmd?.checked) r.node.setAttribute('aria-checked', String(on)); else r.node.removeAttribute('aria-checked');
      r.node.setAttribute('role', cmd?.checked ? 'menuitemcheckbox' : 'menuitem');
    }
  }

  close(): void {
    window.clearTimeout(this.aim);
    this.closeSub();
    if (this.panel.hidden) return;
    const hadFocus = this.panel.contains(document.activeElement);
    this.panel.hidden = true;
    this.onClose?.();
    if (!this.parent && hadFocus) this.returnTo?.focus?.({ preventScroll: true });
    this.returnTo = null;
  }
}

export class MenuBar {
  private readonly menus: Array<{ btn: HTMLButtonElement; menu: PopupMenu; def: MenuDef }> = [];
  private openIndex = -1;
  private aim = 0;
  private from: Pt | null = null;
  private altLone = false;
  private barBack: HTMLElement | null = null;

  constructor(private readonly host: HTMLElement, commands: Commands, defs: MenuDef[], opts: MenuOptions = {}) {
    host.setAttribute('role', 'menubar');
    defs.forEach((def, i) => {
      const btn = el<HTMLButtonElement>('<button class="fs-menu-btn" type="button" role="menuitem" aria-haspopup="menu" aria-expanded="false"></button>');
      btn.textContent = def.label;
      btn.dataset.menu = def.label.toLowerCase();
      host.appendChild(btn);
      const menu = new PopupMenu(commands, null, false, opts);
      menu.setItems(itemsOf(def));
      menu.onClose = () => { if (this.openIndex === i) { this.openIndex = -1; setClass(btn, 'is-open', false); btn.setAttribute('aria-expanded', 'false'); } };
      menu.onStep = (dir) => this.step(i, dir, true);
      btn.addEventListener('pointerdown', (e) => { if (e.button !== 0) return; e.preventDefault(); if (this.openIndex === i) this.close(); else this.open(i); });
      btn.addEventListener('pointerenter', (e) => this.over(i, e, true));
      btn.addEventListener('pointermove', (e) => this.over(i, e, false));
      btn.addEventListener('keydown', (e) => {
        if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
        const stop = (): void => { e.preventDefault(); e.stopPropagation(); };
        if (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown' || e.key === 'ArrowUp') { stop(); this.open(i, true); }
        else if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { stop(); this.step(i, e.key === 'ArrowRight' ? 1 : -1, false); }
        else if (e.key === 'Home') { stop(); this.menus[0]?.btn.focus(); }
        else if (e.key === 'End') { stop(); this.menus[this.menus.length - 1]?.btn.focus(); }
        else if (e.key === 'Escape') { stop(); this.leaveBar(); }
        else if (e.key.length === 1 && /\S/.test(e.key)) { const hit = this.byLetter(e.key); if (hit >= 0) { stop(); this.open(hit, true); } }
      });
      this.menus.push({ btn, menu, def });
    });
    document.addEventListener('pointerdown', (e) => {
      const m = this.menus[this.openIndex];
      if (!m) return;
      const t = e.target as Node;
      if (!m.menu.contains(t) && !m.btn.contains(t)) this.close();
    }, true);
    window.addEventListener('blur', () => { this.close(); this.dropAlt(); });
    window.addEventListener('resize', () => this.close());
    document.addEventListener('pointerdown', () => this.dropAlt(), true);
    document.addEventListener('keydown', (e) => this.keyDown(e), true);
    document.addEventListener('keyup', (e) => this.keyUp(e), true);
  }

  get isOpen(): boolean { return this.openIndex >= 0; }

  private byLetter(letter: string): number {
    return this.menus.findIndex((m) => (m.btn.textContent ?? '').trim().charAt(0).toLowerCase() === letter.toLowerCase());
  }

  private dropAlt(): void {
    this.altLone = false;
    setClass(document.documentElement, 'is-menu-mnemonics', false);
  }

  private leaveBar(): void {
    const back = this.barBack;
    this.barBack = null;
    if (back?.isConnected && back !== document.body) back.focus(); else (document.activeElement as HTMLElement | null)?.blur();
  }

  private keyDown(e: KeyboardEvent): void {
    const alone = !e.ctrlKey && !e.metaKey && !e.shiftKey;
    const ready = this.openIndex < 0 && alone && !anyDialogOpen() && !isMac && this.host.getClientRects().length > 0 && !(e.target instanceof Element && e.target.closest('.xterm'));
    if (e.key === 'Alt') {
      if (ready && !e.repeat) { this.altLone = true; setClass(document.documentElement, 'is-menu-mnemonics', true); }
      return;
    }
    this.altLone = false;
    if (!ready) return;
    const hit = e.key === 'F10' && !e.altKey ? 0 : e.altKey && /^Key[A-Z]$/.test(e.code) ? this.byLetter(e.code.slice(3)) : -1;
    if (hit < 0) return;
    e.preventDefault();
    e.stopPropagation();
    this.dropAlt();
    this.open(hit, true);
  }

  private keyUp(e: KeyboardEvent): void {
    if (e.key !== 'Alt') return;
    const lone = this.altLone;
    this.dropAlt();
    if (!lone || this.openIndex >= 0 || anyDialogOpen()) return;
    e.preventDefault();
    const from = document.activeElement;
    if (from instanceof HTMLElement && !this.host.contains(from)) this.barBack = from;
    this.menus[0]?.btn.focus();
  }

  private step(i: number, dir: -1 | 1, opened: boolean): void {
    const n = this.menus.length;
    const next = (i + dir + n) % n;
    if (opened) this.open(next, true);
    else this.menus[next]?.btn.focus();
  }

  private over(i: number, e: PointerEvent, entered: boolean): void {
    if (this.openIndex < 0 || this.openIndex === i) { if (entered) window.clearTimeout(this.aim); return; }
    if (entered) this.from = cameFrom(e);
    window.clearTimeout(this.aim);
    const cur = this.menus[this.openIndex];
    if (!cur) return;
    if (!this.from || !within(this.from, e, cur.menu.panel.getBoundingClientRect())) { this.open(i); return; }
    this.aim = window.setTimeout(() => { if (this.openIndex >= 0 && this.openIndex !== i && this.menus[i]?.btn.matches(':hover')) this.open(i); }, AIM_MS);
  }

  open(i: number, focusFirst = false): void {
    const m = this.menus[i];
    if (!m) return;
    this.close();
    m.menu.setItems(itemsOf(m.def));
    this.openIndex = i;
    setClass(m.btn, 'is-open', true);
    m.btn.setAttribute('aria-expanded', 'true');
    const b = m.btn.getBoundingClientRect();
    m.menu.openAt(b.left, b.bottom + 4, true, focusFirst);
  }

  close(): void {
    window.clearTimeout(this.aim);
    const m = this.menus[this.openIndex];
    if (!m) return;
    this.openIndex = -1;
    setClass(m.btn, 'is-open', false);
    m.btn.setAttribute('aria-expanded', 'false');
    m.menu.close();
  }
}
