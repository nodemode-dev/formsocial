import type { Script } from '../../api/types';
import { el, patchList, q, setClass, setHidden, setStyleVar, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { secs, sortedBeats, spokenLine, STATUS_BADGE, STATUS_LABEL } from './data';
import type { AudioState } from './state';

const FILTERS: Array<{ v: string; label: string }> = [
  { v: 'all', label: 'All' }, { v: 'todo', label: 'Not voiced' }, { v: 'voiced', label: 'Voiced' }, { v: 'rendered', label: 'Rendered' },
];

interface Row { s: Script; voiced: number; total: number; over: number }

export class ScriptList {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly empty: HTMLElement;
  private readonly search: HTMLInputElement;
  private filter = 'all';
  private selected = '';

  constructor(private readonly st: AudioState, private readonly open: (id: string) => void) {
    this.root = el(`<aside class="fs-audio-side" aria-label="Scripts">
  <div class="fs-audio-side-head">
    <div class="fs-audio-side-title"><h2 class="fs-section-title">Scripts</h2><span class="fs-badge is-count" data-k="count">0</span></div>
    <label class="fs-search">${icon('search', 14)}<input type="search" placeholder="Find a script" aria-label="Find a script"></label>
    <div class="fs-seg is-quiet" role="group" aria-label="Show scripts">${FILTERS.map((f) => `<button type="button" data-f="${f.v}" aria-pressed="${f.v === 'all'}">${f.label}</button>`).join('')}</div>
  </div>
  <div class="fs-list fs-audio-list" role="listbox" aria-label="Scripts">${[1, 2, 3, 4, 5, 6].map((i) => `<div class="fs-row is-skeleton" data-key="__s${i}"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title">Script</span><span class="fs-row-sub">Length</span></span></div>`).join('')}</div>
  <div class="fs-empty is-compact" hidden><span class="fs-empty-icon">${icon('audio', 18)}</span><span class="fs-empty-title">No scripts match</span><span class="fs-empty-note">Change the search or the filter.</span></div>
</aside>`);
    this.list = q(this.root, '.fs-audio-list');
    this.empty = q(this.root, '.fs-empty');
    this.search = q<HTMLInputElement>(this.root, 'input');
    this.search.addEventListener('input', () => this.paint());
    q(this.root, '.fs-seg').addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('button[data-f]');
      if (!b?.dataset.f) return;
      this.filter = b.dataset.f;
      for (const x of Array.from(q(this.root, '.fs-seg').children) as HTMLElement[]) x.setAttribute('aria-pressed', String(x.dataset.f === this.filter));
      this.paint();
    });
    this.list.addEventListener('click', (e) => {
      const r = (e.target as HTMLElement).closest<HTMLElement>('.fs-row[data-key]');
      if (r?.dataset.key && !r.dataset.key.startsWith('__')) this.open(r.dataset.key);
    });
    this.list.addEventListener('keydown', (e) => {
      const r = (e.target as HTMLElement).closest<HTMLElement>('.fs-row[data-key]');
      if (!r) return;
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); if (r.dataset.key) this.open(r.dataset.key); return; }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        const next = (e.key === 'ArrowDown' ? r.nextElementSibling : r.previousElementSibling) as HTMLElement | null;
        if (next) { this.rove(next); next.focus(); }
      }
    });
  }

  setSelected(id: string): void {
    this.selected = id;
    const rows = Array.from(this.list.children) as HTMLElement[];
    for (const r of rows) {
      const on = r.dataset.key === id;
      setClass(r, 'is-selected', on);
      r.setAttribute('aria-selected', String(on));
    }
    const cur = rows.find((r) => r.tabIndex === 0 && r.isConnected);
    if (!cur || !this.list.contains(document.activeElement)) this.rove(rows.find((r) => r.dataset.key === id) ?? rows[0] ?? null);
  }

  private rove(to: HTMLElement | null): void {
    for (const r of Array.from(this.list.children) as HTMLElement[]) { const t = r === to ? 0 : -1; if (r.tabIndex !== t) r.tabIndex = t; }
  }

  focusSearch(): void { this.search.focus(); }

  private rows(): Row[] {
    return this.st.scripts.map((s) => {
      const lines = sortedBeats(s).filter((b) => spokenLine(b.line));
      let voiced = 0, over = 0;
      for (const b of lines) {
        if (!b.take_id) continue;
        voiced += 1;
        const t = this.st.voiceTakes.get(b.take_id);
        if (t && t.overrun_ms > 0) over += 1;
      }
      return { s, voiced, total: lines.length, over };
    });
  }

  paint(): void {
    const text = this.search.value.trim().toLowerCase();
    const all = this.rows();
    const shown = all.filter(({ s }) => {
      if (this.filter === 'todo' && (s.status === 'voiced' || s.status === 'rendered')) return false;
      if (this.filter === 'voiced' && s.status !== 'voiced') return false;
      if (this.filter === 'rendered' && s.status !== 'rendered') return false;
      return !text || `${s.number} ${s.title} ${s.full_read}`.toLowerCase().includes(text);
    }).sort((a, b) => a.s.seq - b.s.seq);
    setText(q(this.root, '[data-k="count"]'), String(all.length));
    patchList(this.list, shown, {
      key: (r) => r.s.id,
      create: (r) => {
        const n = el(`<div class="fs-row fs-audio-srow" tabindex="-1" role="option" aria-selected="false"><span class="fs-row-avatar fs-mono"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span><span class="fs-meter" role="presentation"><span></span></span></span><span class="fs-row-meta"><span class="fs-audio-over" hidden>${icon('warn', 12)}<span data-k="n"></span></span><span class="fs-badge"></span></span></div>`);
        this.paintRow(n, r);
        return n;
      },
      update: (n, r) => this.paintRow(n, r),
    });
    setHidden(this.empty, shown.length > 0 || all.length === 0);
    this.setSelected(this.selected);
  }

  private paintRow(n: HTMLElement, r: Row): void {
    const s = r.s;
    setText(q(n, '.fs-row-avatar'), s.number || String(s.seq));
    setText(q(n, '.fs-row-title'), s.title || 'Untitled script');
    setTitle(n, s.title);
    setText(q(n, '.fs-row-sub'), `${secs(s.length_ms)} · ${r.total ? `${r.voiced} of ${r.total} beats voiced` : 'no lines to voice'}`);
    setStyleVar(q(n, '.fs-meter'), '--fs-meter', `${r.total ? Math.round((r.voiced / r.total) * 100) : 0}%`);
    const over = q(n, '.fs-audio-over');
    setHidden(over, r.over === 0);
    setText(q(over, '[data-k="n"]'), String(r.over));
    setTitle(over, r.over ? `${r.over} chosen ${r.over === 1 ? 'take runs' : 'takes run'} past the beat` : '');
    const badge = q(n, '.fs-badge');
    badge.dataset.st = STATUS_BADGE[s.status];
    setText(badge, STATUS_LABEL[s.status]);
  }
}
