import type { Take } from '../../api/types';
import { focusables } from '../../ui/kit/dialogs';
import { el, patchList, q, setClass, setDisabled, setText, setTitle } from '../../ui/kit/dom';
import { ago, fileUrl, secs, spokenMs } from './data';
import { onPlaying, playIcons, playing, setPlayIcon, toggle } from './player';
import type { Hub } from './state';

const STATE: Record<Take['status'], { st: string; label: string }> = {
  pending: { st: 'queued', label: 'Making' }, ready: { st: 'unchecked', label: 'Ready' }, chosen: { st: 'approved', label: 'Chosen' },
  rejected: { st: 'archived', label: 'Rejected' }, failed: { st: 'failed', label: 'Failed' },
};

export function takeRow(): HTMLElement {
  return el(`<div class="fs-row fs-audio-take-row"><button class="fs-icon-btn is-sm" type="button" data-act="play" aria-label="Play this take">${playIcons(14)}</button><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-badge"></span><button class="fs-btn fs-btn-sm" type="button" data-act="choose">Choose</button><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="reject">Reject</button></span></div>`);
}

export function paintTakeRow(n: HTMLElement, t: Take, title: string, sub: string): void {
  n.dataset.take = t.id;
  setText(q(n, '.fs-row-title'), title);
  setTitle(q(n, '.fs-row-title'), title);
  setText(q(n, '.fs-row-sub'), t.status === 'failed' ? (t.error || 'This take failed.') : sub);
  const badge = q(n, '.fs-badge');
  const s = STATE[t.status];
  badge.dataset.st = s.st;
  setText(badge, s.label);
  setDisabled(q<HTMLButtonElement>(n, '[data-act="play"]'), !t.asset_id);
  setDisabled(q<HTMLButtonElement>(n, '[data-act="choose"]'), t.status === 'chosen' || t.status === 'failed' || !t.asset_id);
  setDisabled(q<HTMLButtonElement>(n, '[data-act="reject"]'), t.status === 'rejected');
  setPlayIcon(q(n, '[data-act="play"]'), playing() === `take:${t.id}`);
}

export function wireTakeRows(list: HTMLElement, hub: Hub): void {
  list.addEventListener('click', (e) => {
    const t = e.target as HTMLElement;
    const id = t.closest<HTMLElement>('[data-take]')?.dataset.take ?? '';
    const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
    const take = hub.takeById(id);
    if (!take || !act) return;
    if (act === 'play' && take.asset_id) toggle(`take:${take.id}`, fileUrl(take.asset_id), (m) => hub.ctx.toast(m, 'error'));
    if (act === 'choose') void hub.choose(take.id);
    if (act === 'reject') void hub.reject(take.id);
  });
  onPlaying((key) => {
    for (const n of Array.from(list.children) as HTMLElement[]) {
      const b = n.querySelector<HTMLElement>('[data-act="play"]');
      if (b) setPlayIcon(b, key === `take:${n.dataset.take ?? ''}`);
    }
  });
}

export class TakesPop {
  private readonly pop: HTMLElement;
  private readonly list: HTMLElement;
  private beatId = '';
  private anchor: HTMLElement | null = null;

  constructor(private readonly hub: Hub) {
    this.pop = el(`<div class="fs-pop fs-audio-takes-pop" role="dialog" aria-label="Takes" hidden><div class="fs-pop-head"></div><div class="fs-list"></div><p class="fs-note fs-audio-pop-note">Choose puts a take in the mix. Reject keeps it out of the list of good takes.</p></div>`);
    this.list = q(this.pop, '.fs-list');
    document.getElementById('overlay-root')?.append(this.pop);
    wireTakeRows(this.list, hub);
    this.pop.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); this.close(true); return; }
      if (e.key === 'Tab') {
        const f = focusables(this.pop);
        const first = f[0], last = f[f.length - 1];
        if (!first || !last) return;
        if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      }
    });
    document.addEventListener('pointerdown', (e) => {
      if (this.pop.hidden) return;
      const t = e.target as Node;
      if (this.pop.contains(t) || this.anchor?.contains(t)) return;
      this.close(false);
    }, true);
    window.addEventListener('resize', () => this.place());
  }

  get openFor(): string { return this.pop.hidden ? '' : this.beatId; }

  open(beatId: string, anchor: HTMLElement, fromKeyboard: boolean): void {
    if (!this.pop.hidden && this.beatId === beatId) { this.close(true); return; }
    this.beatId = beatId;
    this.anchor = anchor;
    this.paint();
    this.pop.hidden = false;
    anchor.setAttribute('aria-expanded', 'true');
    this.place();
    if (fromKeyboard) focusables(this.pop)[0]?.focus();
  }

  close(refocus: boolean): void {
    if (this.pop.hidden) return;
    this.pop.hidden = true;
    this.anchor?.setAttribute('aria-expanded', 'false');
    if (refocus) this.anchor?.focus();
  }

  paint(): void {
    if (!this.beatId) return;
    const beat = this.hub.st.script?.beats.find((b) => b.id === this.beatId);
    if (!beat) { this.close(false); return; }
    const takes = this.hub.st.takes.filter((t) => t.beat_id === this.beatId).sort((a, b) => b.created_at - a.created_at);
    setText(q(this.pop, '.fs-pop-head'), `Beat ${beat.position + 1} · ${takes.length} ${takes.length === 1 ? 'take' : 'takes'} · window ${secs(beat.end_ms - beat.start_ms)}`);
    patchList(this.list, takes, {
      key: (t) => t.id,
      create: (t) => { const n = takeRow(); this.paintRow(n, t); return n; },
      update: (n, t) => this.paintRow(n, t),
    });
  }

  private paintRow(n: HTMLElement, t: Take): void {
    const speed = this.hub.st.speeds.get(t.id);
    const over = t.overrun_ms > 0 ? ` · ${secs(t.overrun_ms)} over` : '';
    const title = `${secs(spokenMs(t))} spoken${over}`;
    const sub = [`length ${secs(t.duration_ms)}`, speed ? `speed ${speed.toFixed(2)}` : 'speed not known', `${t.cost_credits} credits`, ago(t.created_at)].join(' · ');
    paintTakeRow(n, t, title, sub);
    setClass(n, 'fs-audio-take-over', t.overrun_ms > 0);
  }

  private place(): void {
    if (this.pop.hidden || !this.anchor) return;
    const r = this.anchor.getBoundingClientRect();
    const w = this.pop.offsetWidth, h = this.pop.offsetHeight;
    const left = Math.max(8, Math.min(r.right - w, window.innerWidth - w - 8));
    const top = r.bottom + 6 + h <= window.innerHeight - 8 ? r.bottom + 6 : Math.max(8, r.top - 6 - h);
    this.pop.style.left = `${Math.round(left)}px`;
    this.pop.style.top = `${Math.round(top)}px`;
  }
}
