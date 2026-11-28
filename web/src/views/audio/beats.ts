import type { Beat, Take } from '../../api/types';
import { el, patchList, q, setClass, setDisabled, setHidden, setStyleVar, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { fileUrl, range, secs, sortedBeats, spokenLine, spokenMs } from './data';
import { onPlaying, playIcons, playing, setPlayIcon, toggle } from './player';
import type { Hub } from './state';

export interface BeatJob { state: 'waiting' | 'reading'; progress: number; note: string }

export class BeatsTable {
  readonly root: HTMLElement;
  private readonly body: HTMLElement;
  private jobs = new Map<string, BeatJob>();

  constructor(private readonly hub: Hub) {
    this.root = el(`<section class="fs-section fs-audio-beats">
  <div class="fs-section-head"><h2 class="fs-section-title">Beats</h2><span class="fs-note" data-k="sum"></span></div>
  <div class="fs-table">
    <div class="fs-table-head"><span>#</span><span>Time</span><span>On screen</span><span>Voice-over line</span><span>Window</span><span>Chosen take</span><span></span></div>
    <div class="fs-audio-beat-rows"></div>
  </div>
  <div class="fs-empty is-compact" hidden><span class="fs-empty-icon">${icon('audio', 18)}</span><span class="fs-empty-title">This script has no beats</span><span class="fs-empty-note">Beats come from the VO script import.</span></div>
</section>`);
    this.body = q(this.root, '.fs-audio-beat-rows');
    this.body.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const row = t.closest<HTMLElement>('.fs-table-row');
      const id = row?.dataset.key ?? '';
      if (!id) return;
      this.hub.select(id);
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (act === 'gen') { if (this.hub.keyMissing()) this.hub.openKeySettings(); else void this.hub.generateBeat(id); }
      if (act === 'takes') this.hub.openTakes(id, t.closest<HTMLElement>('[data-act]') as HTMLElement, e.detail === 0);
      if (act === 'play') this.play(id);
    });
    this.body.addEventListener('focusin', (e) => {
      const id = (e.target as HTMLElement).closest<HTMLElement>('.fs-table-row')?.dataset.key;
      if (id && id !== this.hub.st.selected) this.hub.select(id);
    });
    this.body.addEventListener('keydown', (e) => {
      const ta = e.target as HTMLElement;
      if (!(ta instanceof HTMLTextAreaElement)) return;
      if (e.key === 'Escape') { const row = ta.closest<HTMLElement>('.fs-table-row'); const b = this.beat(row?.dataset.key ?? ''); if (b) ta.value = b.line; ta.blur(); }
      if (e.key === 'Enter' && !e.shiftKey && !e.ctrlKey && !e.metaKey) { e.preventDefault(); ta.blur(); }
    });
    this.body.addEventListener('focusout', (e) => {
      const ta = e.target as HTMLElement;
      if (!(ta instanceof HTMLTextAreaElement)) return;
      const id = ta.closest<HTMLElement>('.fs-table-row')?.dataset.key ?? '';
      const b = this.beat(id);
      if (!b || ta.value.trim() === b.line.trim()) return;
      const row = ta.closest<HTMLElement>('.fs-table-row') as HTMLElement;
      setText(q(row, '.fs-audio-line-state'), 'Saving...');
      void this.hub.saveLine(id, ta.value.trim()).then((ok) => {
        setText(q(row, '.fs-audio-line-state'), ok ? 'Saved' : 'Not saved');
        window.setTimeout(() => setText(q(row, '.fs-audio-line-state'), ''), 1600);
      });
    });
    onPlaying(() => this.paintPlaying());
  }

  private beat(id: string): Beat | undefined { return this.hub.st.script?.beats.find((b) => b.id === id); }

  private play(beatId: string): void {
    const b = this.beat(beatId);
    const t = b?.take_id ? this.hub.takeById(b.take_id) : undefined;
    if (!t?.asset_id) return;
    toggle(`take:${t.id}`, fileUrl(t.asset_id), (m) => this.hub.ctx.toast(m, 'error'));
  }

  setJobs(jobs: Map<string, BeatJob>): void { this.jobs = jobs; this.paint(); }

  rowOf(id: string): HTMLElement | null { return this.body.querySelector<HTMLElement>(`.fs-table-row[data-key="${CSS.escape(id)}"]`); }

  focusLine(id: string): void { this.rowOf(id)?.querySelector<HTMLTextAreaElement>('textarea')?.focus(); }

  paint(): void {
    const s = this.hub.st.script;
    const beats = s ? sortedBeats(s) : [];
    patchList(this.body, beats, {
      key: (b) => b.id,
      create: (b) => {
        const n = el(`<div class="fs-table-row fs-audio-beat">
  <span class="fs-cell is-num fs-audio-pos"></span>
  <span class="fs-cell is-num fs-audio-time"></span>
  <span class="fs-cell fs-audio-onscreen"></span>
  <span class="fs-cell fs-audio-line"><textarea class="fs-input" rows="2" spellcheck="true" placeholder="no line" aria-label="Voice-over line"></textarea><span class="fs-audio-line-state fs-note"></span></span>
  <span class="fs-cell is-num fs-audio-win"></span>
  <span class="fs-cell fs-audio-take">
    <span class="fs-audio-take-info"><button class="fs-icon-btn is-sm" type="button" data-act="play" aria-label="Play the chosen take">${playIcons(14)}</button><span class="fs-audio-take-len fs-mono"></span><span class="fs-audio-flag"></span></span>
    <span class="fs-audio-take-job"><span class="fs-audio-job-text"></span><span class="fs-meter" role="presentation"><span></span></span></span>
  </span>
  <span class="fs-cell fs-audio-acts"><button class="fs-btn fs-btn-sm" type="button" data-act="gen"></button><button class="fs-icon-btn is-sm fs-audio-takes-btn" type="button" data-act="takes" aria-haspopup="dialog">${icon('more', 14)}<span class="fs-audio-takes-n fs-mono"></span></button></span>
</div>`);
        this.paintRow(n, b);
        return n;
      },
      update: (n, b) => this.paintRow(n, b),
    });
    setHidden(q(this.root, '.fs-empty'), beats.length > 0 || !s);
    const spoken = beats.filter((b) => spokenLine(b.line));
    const done = spoken.filter((b) => !!b.take_id).length;
    const over = spoken.filter((b) => { const t = b.take_id ? this.hub.takeById(b.take_id) : undefined; return !!t && t.overrun_ms > 0; }).length;
    setText(q(this.root, '[data-k="sum"]'), s ? `${beats.length} beats · ${done} of ${spoken.length} lines voiced${over ? ` · ${over} run past their window` : ''}` : '');
    this.paintPlaying();
  }

  private paintRow(n: HTMLElement, b: Beat): void {
    const hub = this.hub;
    const line = spokenLine(b.line);
    setText(q(n, '.fs-audio-pos'), String(b.position + 1));
    setText(q(n, '.fs-audio-time'), range(b.start_ms, b.end_ms));
    const on = q(n, '.fs-audio-onscreen');
    setText(on, b.on_screen);
    setTitle(on, b.on_screen);
    const ta = q<HTMLTextAreaElement>(n, 'textarea');
    if (document.activeElement !== ta && ta.value !== b.line) ta.value = b.line;
    setText(q(n, '.fs-audio-win'), secs(b.end_ms - b.start_ms));
    setClass(n, 'is-selected', hub.st.selected === b.id);
    const take = b.take_id ? hub.takeById(b.take_id) : undefined;
    const info = q(n, '.fs-audio-take-info');
    const playBtn = q<HTMLButtonElement>(info, '[data-act="play"]');
    setDisabled(playBtn, !take?.asset_id);
    const flag = q(n, '.fs-audio-flag');
    if (!line) {
      setText(q(info, '.fs-audio-take-len'), 'no line');
      setText(flag, '');
    } else if (!take) {
      setText(q(info, '.fs-audio-take-len'), 'No take yet');
      setText(flag, '');
    } else {
      setText(q(info, '.fs-audio-take-len'), secs(spokenMs(take)));
      setText(flag, take.overrun_ms > 0 ? `${secs(take.overrun_ms)} over` : take.status === 'failed' ? 'Failed' : 'Fits');
    }
    setClass(flag, 'is-over', !!take && take.overrun_ms > 0);
    setClass(flag, 'is-fits', !!take && take.overrun_ms <= 0 && take.status !== 'failed');
    setHidden(playBtn, !line);
    setClass(q(info, '.fs-audio-take-len'), 'is-muted', !take);
    const job = this.jobs.get(b.id);
    setClass(n, 'has-job', !!job);
    const jobEl = q(n, '.fs-audio-take-job');
    setText(q(jobEl, '.fs-audio-job-text'), job ? (job.state === 'waiting' ? 'Waiting' : job.note || 'Reading') : '');
    setStyleVar(q(jobEl, '.fs-meter'), '--fs-meter', `${Math.round((job?.progress ?? 0) * 100)}%`);
    const gen = q<HTMLButtonElement>(n, '[data-act="gen"]');
    const missing = hub.keyMissing();
    setText(gen, missing ? 'Add key' : take ? 'Again' : 'Generate');
    setTitle(gen, missing ? 'ElevenLabs has no key yet. Open Settings to add it.' : take ? 'Make another take of this line' : 'Make a take of this line');
    setClass(gen, 'is-gone', !line);
    setDisabled(gen, !line || (!!job && !missing));
    const all = hub.st.takes.filter((t) => t.beat_id === b.id);
    const tb = q<HTMLButtonElement>(n, '[data-act="takes"]');
    setText(q(tb, '.fs-audio-takes-n'), all.length ? String(all.length) : '');
    tb.setAttribute('aria-label', `Takes of beat ${b.position + 1}: ${all.length}`);
    setTitle(tb, `Every take of this beat (${all.length})`);
    setDisabled(tb, all.length === 0);
  }

  private paintPlaying(): void {
    const key = playing();
    for (const n of Array.from(this.body.children) as HTMLElement[]) {
      const b = this.beat(n.dataset.key ?? '');
      const on = !!b?.take_id && key === `take:${b.take_id}`;
      const btn = n.querySelector<HTMLElement>('[data-act="play"]');
      if (!btn) continue;
      setPlayIcon(btn, on);
      btn.setAttribute('aria-label', on ? 'Stop the take' : 'Play the chosen take');
    }
  }
}

export function takeLabel(t: Take, speed: number | undefined): string {
  const parts = [secs(t.duration_ms)];
  if (speed) parts.push(`speed ${speed.toFixed(2)}`);
  parts.push(`${t.cost_credits} credits`);
  return parts.join(' · ');
}
