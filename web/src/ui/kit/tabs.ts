import { el, patchList, setClass, setText, setTitle } from './dom';
import { icon } from './icons';

export interface TabItem {
  id: string;
  title: string;
  active: boolean;
  saving: boolean;
}

export interface TabHooks {
  activate(id: string): void;
  close(id: string): void;
  menu?(id: string, x: number, y: number): void;
  add?(): void;
}

export class TabStrip {
  private readonly list: HTMLElement;

  constructor(host: HTMLElement, private readonly hooks: TabHooks, private readonly untitled = 'Untitled post') {
    this.list = el('<div class="fs-tab-list" role="tablist" aria-label="Open posts"></div>');
    host.append(this.list);
    if (hooks.add) {
      const add = el<HTMLButtonElement>(`<button class="fs-tab-add" type="button" title="New post" aria-label="New post">${icon('plus', 14)}</button>`);
      host.append(add);
      add.addEventListener('click', () => hooks.add?.());
    }
    host.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const tab = t.closest<HTMLElement>('.fs-tab');
      if (!tab?.dataset.key) return;
      if (t.closest('.fs-tab-close')) hooks.close(tab.dataset.key);
      else hooks.activate(tab.dataset.key);
    });
    host.addEventListener('auxclick', (e) => {
      const tab = (e.target as HTMLElement).closest<HTMLElement>('.fs-tab');
      if (e.button === 1 && tab?.dataset.key) { e.preventDefault(); hooks.close(tab.dataset.key); }
    });
    host.addEventListener('contextmenu', (e) => {
      const tab = (e.target as HTMLElement).closest<HTMLElement>('.fs-tab');
      if (!tab?.dataset.key || !hooks.menu) return;
      e.preventDefault();
      hooks.menu(tab.dataset.key, e.clientX, e.clientY);
    });
    host.addEventListener('keydown', (e) => {
      const tab = (e.target as HTMLElement).closest<HTMLElement>('.fs-tab');
      if (!tab?.dataset.key || (e.target as HTMLElement).closest('.fs-tab-close')) return;
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); hooks.activate(tab.dataset.key); }
      else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); hooks.close(tab.dataset.key); }
      else if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
        e.preventDefault();
        const sib = (e.key === 'ArrowRight' ? tab.nextElementSibling : tab.previousElementSibling) as HTMLElement | null;
        sib?.focus();
      }
    });
  }

  render(tabs: TabItem[]): void {
    patchList(this.list, tabs, {
      key: (t) => t.id,
      create: (t) => {
        const node = el(`<div class="fs-tab" role="tab" tabindex="0" aria-selected="false"><span class="fs-tab-dot" aria-hidden="true"></span><span class="fs-tab-name"></span><button class="fs-tab-close" type="button" tabindex="-1" aria-label="Close tab" title="Close tab">${icon('close', 12)}</button></div>`);
        this.paint(node, t);
        return node;
      },
      update: (node, t) => this.paint(node, t),
    });
    const on = this.list.querySelector<HTMLElement>('.fs-tab[aria-selected="true"]');
    if (on) {
      const box = this.list.getBoundingClientRect();
      const r = on.getBoundingClientRect();
      if (r.left < box.left || r.right > box.right) on.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  }

  private paint(node: HTMLElement, t: TabItem): void {
    const name = t.title.trim() || this.untitled;
    setText(node.querySelector('.fs-tab-name'), name);
    setTitle(node, name);
    if (node.getAttribute('aria-selected') !== String(t.active)) node.setAttribute('aria-selected', String(t.active));
    setClass(node, 'is-saving', t.saving);
  }
}
