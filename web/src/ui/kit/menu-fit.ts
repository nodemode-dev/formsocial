import { setClass } from './dom';

export const MENU_PAD = 4;
const MENU_SHARE = 0.75;

export const menuCap = (top: number): number => Math.max(0, Math.min(Math.floor(window.innerHeight * MENU_SHARE), Math.floor(window.innerHeight - top - MENU_PAD)));

export const barFloor = (): number => {
  const r = document.querySelector('.fs-menubar')?.getBoundingClientRect();
  return r && r.height > 0 ? r.bottom + MENU_PAD : MENU_PAD;
};

export const MORE_HTML = '<div class="fs-menu-more" aria-hidden="true"><svg viewBox="0 0 12 8"><path d="M1.5 1.5 6 6l4.5-4.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg></div>';

export function showMore(card: HTMLElement, list: HTMLElement, instant = false): void {
  const more = !card.hidden && list.scrollHeight - list.clientHeight - list.scrollTop > 1;
  if (instant) setClass(card, 'no-fade', true);
  setClass(card, 'has-more', more);
  if (instant) { void getComputedStyle(card.lastElementChild ?? card).opacity; setClass(card, 'no-fade', false); }
}

export function placePop(pop: HTMLElement, anchor: DOMRect, align: 'left' | 'right' = 'right'): void {
  const floor = barFloor();
  pop.style.maxHeight = `${menuCap(floor)}px`;
  const w = pop.offsetWidth, h = pop.offsetHeight;
  const below = anchor.bottom + MENU_PAD, above = anchor.top - MENU_PAD - h;
  const x = align === 'right' ? anchor.right - w : anchor.left;
  const y = below + h <= window.innerHeight - MENU_PAD ? below : above >= floor ? above : Math.max(floor, window.innerHeight - h - MENU_PAD);
  pop.style.left = `${Math.round(Math.max(MENU_PAD, Math.min(x, window.innerWidth - w - MENU_PAD)))}px`;
  pop.style.top = `${Math.round(y)}px`;
}
