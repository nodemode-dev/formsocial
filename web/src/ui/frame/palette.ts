import { api } from '../../api/client';
import { brandMark } from '../kit/brand';
import { formatKeys, type Command, type Commands } from '../kit/commands';
import { Dialog, trapTab } from '../kit/dialogs';
import { el, patchList, q, setClass, setHidden, setText } from '../kit/dom';
import { icon } from '../kit/icons';

export class Palette {
  private readonly pop: HTMLElement;
  private readonly input: HTMLInputElement;
  private readonly list: HTMLElement;
  private readonly none: HTMLElement;
  private picked = 0;
  private shown: Command[] = [];
  private returnTo: HTMLElement | null = null;

  constructor(private readonly commands: Commands) {
    this.pop = el(`<div class="fs-search-pop" role="dialog" aria-modal="true" aria-label="Find a command" hidden><input class="fs-pal-input" type="search" placeholder="Type a command" aria-label="Type a command" spellcheck="false" autocomplete="off"><div class="fs-pal-list" role="listbox" aria-label="Commands"></div><p class="fs-pal-empty" hidden>No command matches that.</p></div>`);
    this.input = q<HTMLInputElement>(this.pop, 'input');
    this.list = q(this.pop, '.fs-pal-list');
    this.none = q(this.pop, '.fs-pal-empty');
    document.getElementById('overlay-root')?.appendChild(this.pop);
    this.input.addEventListener('input', () => { this.picked = 0; this.fill(); });
    this.pop.addEventListener('keydown', (e) => {
      e.stopPropagation();
      if (e.key === 'Escape') { e.preventDefault(); this.close(); return; }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); this.move(e.key === 'ArrowDown' ? 1 : -1); return; }
      if (e.key === 'Enter') { e.preventDefault(); this.runPicked(); return; }
      trapTab(this.pop, e);
    });
    this.list.addEventListener('click', (e) => {
      const row = (e.target as HTMLElement).closest<HTMLElement>('.fs-pal-item');
      if (!row?.dataset.key) return;
      this.picked = this.shown.findIndex((c) => c.id === row.dataset.key);
      this.runPicked();
    });
    document.addEventListener('pointerdown', (e) => { if (!this.pop.hidden && !this.pop.contains(e.target as Node)) this.close(); }, true);
  }

  get isOpen(): boolean { return !this.pop.hidden; }

  open(): void {
    if (this.isOpen) { this.input.select(); return; }
    this.returnTo = document.activeElement as HTMLElement | null;
    this.input.value = '';
    this.picked = 0;
    this.fill();
    setHidden(this.pop, false);
    this.input.focus();
  }

  close(): void {
    if (!this.isOpen) return;
    setHidden(this.pop, true);
    this.returnTo?.focus?.();
    this.returnTo = null;
  }

  private fill(): void {
    const words = this.input.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const all = this.commands.all().filter((c) => c.id !== 'command-palette' && this.commands.enabled(c));
    this.shown = all.filter((c) => { const label = this.commands.label(c).toLowerCase(); return words.every((w) => label.includes(w)); })
      .sort((a, b) => this.commands.label(a).localeCompare(this.commands.label(b)))
      .slice(0, 60);
    if (this.picked >= this.shown.length) this.picked = Math.max(0, this.shown.length - 1);
    patchList(this.list, this.shown, {
      key: (c) => c.id,
      create: (c) => {
        const row = el(`<button class="fs-pal-item" type="button" role="option" tabindex="-1">${icon(c.icon ?? 'commandPalette', 14)}<span class="fs-pal-label"></span><span class="fs-pal-keys"></span></button>`);
        this.paint(row, c);
        return row;
      },
      update: (row, c) => this.paint(row, c),
    });
    setHidden(this.none, this.shown.length > 0);
    this.mark();
  }

  private paint(row: HTMLElement, c: Command): void {
    setText(q(row, '.fs-pal-label'), this.commands.label(c));
    setText(q(row, '.fs-pal-keys'), this.commands.keyLabel(c));
  }

  private mark(): void {
    Array.from(this.list.children).forEach((n, i) => {
      setClass(n, 'is-picked', i === this.picked);
      n.setAttribute('aria-selected', String(i === this.picked));
    });
    (this.list.children[this.picked] as HTMLElement | undefined)?.scrollIntoView({ block: 'nearest' });
  }

  private move(d: number): void {
    if (!this.shown.length) return;
    this.picked = (this.picked + d + this.shown.length) % this.shown.length;
    this.mark();
  }

  private runPicked(): void {
    const c = this.shown[this.picked];
    if (!c) return;
    this.close();
    this.commands.run(c.id);
  }
}

export class ShortcutsDialog extends Dialog {
  private readonly listEl = el('<div class="fs-keys-list"></div>');
  constructor(private readonly commands: Commands) {
    super('Keyboard Shortcuts', 520);
    this.body.append(el('<p class="fs-note">Shortcuts work anywhere in FormSocial except while you type in a field. Mod is Command on a Mac and Ctrl elsewhere.</p>'), this.listEl);
    this.button('Done', 'primary', () => this.close());
  }
  show(): void {
    const rows = this.commands.all().filter((c) => (c.keys?.length ?? 0) > 0).sort((a, b) => this.commands.label(a).localeCompare(this.commands.label(b)));
    patchList(this.listEl, rows, {
      key: (c) => c.id,
      create: (c) => { const r = el('<div class="fs-keys-row"><span class="fs-keys-label"></span><span class="fs-keys-caps"></span></div>'); this.paint(r, c); return r; },
      update: (r, c) => this.paint(r, c),
    });
    this.open();
  }
  private paint(r: HTMLElement, c: Command): void {
    setText(q(r, '.fs-keys-label'), this.commands.label(c));
    setText(q(r, '.fs-keys-caps'), (c.keys ?? []).map((k) => formatKeys(k)).join('   '));
  }
}

interface About { name?: string; version?: string; licence?: string; notice?: string }

export class AboutDialog extends Dialog {
  private readonly version = el('<span class="fs-about-version fs-mono"></span>');
  private readonly notice = el('<pre class="fs-about-notice"></pre>');
  private loaded = false;
  constructor() {
    super('About FormSocial', 460);
    const head = el(`<div class="fs-about">${brandMark(36)}<div class="fs-about-text"><span class="fs-about-name">FormSocial</span></div></div>`);
    q(head, '.fs-about-text').append(this.version);
    this.body.append(head,
      el('<p class="fs-note">Write, review, voice and publish social posts to your own accounts, for one person or a small team. Self-hosted, one server, one database file.</p>'),
      el('<p class="fs-note">Copyright (C) 2026 NodeAgentc, Inc. · Licence GPL-3.0-only. Parts come from the Form family design system under Apache-2.0 and MIT, and the Inter and JetBrains Mono fonts under the SIL Open Font Licence 1.1.</p>'),
      this.notice);
    this.notice.hidden = true;
    this.button('Done', 'primary', () => this.close());
  }
  show(): void {
    this.open();
    if (this.loaded) return;
    this.loaded = true;
    api.get<About>('/api/about').then((a) => {
      setText(this.version, a.version ? `Version ${a.version}` : '');
      if (a.notice) { setText(this.notice, a.notice); this.notice.hidden = false; }
    }).catch(() => { this.loaded = false; setText(this.version, 'Version not known: the server did not answer.'); });
  }
}
