import type { Beat } from '../../api/types';
import { el, patchList, q, setClass, setDisabled, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { clipsOf, fileUrl, secs, sortedBeats, spokenLine, spokenMs, spokenSpan } from './data';
import { claim, onPlaying, playing, release } from './player';
import type { Hub } from './state';

const KEY = 'read';
const LEAD = 0.3;
const DRIFT = 0.08;

const pct = (ms: number, len: number): string => `${len ? Math.max(0, (ms / len) * 100).toFixed(3) : '0'}%`;

export class Timeline {
  readonly root: HTMLElement;
  private readonly track: HTMLElement;
  private readonly head: HTMLElement;
  private readonly video: HTMLVideoElement;
  private readonly playBtn: HTMLButtonElement;
  private readonly clock: HTMLElement;
  private readonly status: HTMLElement;
  private ac: AudioContext | null = null;
  private buffers = new Map<string, AudioBuffer>();
  private sources: AudioBufferSourceNode[] = [];
  private raf = 0;
  private t0 = 0;
  private run = 0;
  private clipId = '';

  constructor(private readonly hub: Hub) {
    this.root = el(`<section class="fs-section fs-audio-tl-sec">
  <div class="fs-section-head"><h2 class="fs-section-title">Timeline</h2><span class="fs-note">The bar is the whole clip. Each box is a beat's window; the line inside is the chosen take at its spoken length.</span></div>
  <div class="fs-panel fs-audio-tl-panel">
    <div class="fs-audio-tl-body">
      <div class="fs-audio-tl-video"><video muted playsinline preload="metadata" aria-label="First clip of the post, muted"></video><span class="fs-note fs-audio-tl-novideo">This post has no video clip.</span></div>
      <div class="fs-audio-tl-right">
        <div class="fs-audio-tl-track" aria-hidden="true"><div class="fs-audio-tl-beats"></div><div class="fs-audio-tl-head"></div></div>
        <div class="fs-audio-tl-scale fs-mono"><span>0.0 s</span><span data-k="end"></span></div>
        <div class="fs-audio-tl-ctl">
          <button class="fs-btn" type="button" data-act="read">${icon('play', 14)}<span data-k="label">Play read</span></button>
          <span class="fs-mono fs-audio-tl-clock">0.0 / 0.0 s</span>
          <span class="fs-note fs-audio-tl-status"></span>
        </div>
        <p class="fs-note">Play read plays the chosen takes at their beat times over the muted first clip. It is a preview, not the render: the render mixes music, effects and loudness too.</p>
      </div>
    </div>
  </div>
</section>`);
    this.track = q(this.root, '.fs-audio-tl-beats');
    this.head = q(this.root, '.fs-audio-tl-head');
    this.video = q<HTMLVideoElement>(this.root, 'video');
    this.playBtn = q<HTMLButtonElement>(this.root, '[data-act="read"]');
    this.clock = q(this.root, '.fs-audio-tl-clock');
    this.status = q(this.root, '.fs-audio-tl-status');
    this.playBtn.addEventListener('click', () => { if (playing() === KEY) this.stop(); else void this.start(); });
    onPlaying((k) => { const on = k === KEY; setText(q(this.playBtn, '[data-k="label"]'), on ? 'Stop' : 'Play read'); setClass(this.playBtn, 'is-on', on); });
  }

  paint(): void {
    const s = this.hub.st.script;
    const len = s?.length_ms ?? 0;
    const beats = s ? sortedBeats(s) : [];
    setText(q(this.root, '[data-k="end"]'), secs(len));
    patchList(this.track, beats, {
      key: (b) => b.id,
      create: (b) => { const n = el('<div class="fs-audio-tl-beat"><span class="fs-audio-tl-num fs-mono"></span><span class="fs-audio-tl-take"><span class="fs-audio-tl-spill"></span></span></div>'); this.paintBeat(n, b, len); return n; },
      update: (n, b) => this.paintBeat(n, b, len),
    });
    const clip = clipsOf(this.hub.st.post)[0];
    const id = clip?.id ?? '';
    if (id !== this.clipId) {
      this.stop();
      this.clipId = id;
      if (id) this.video.src = fileUrl(id); else this.video.removeAttribute('src');
    }
    setHidden(this.video, !id);
    setHidden(q(this.root, '.fs-audio-tl-novideo'), !!id);
    const any = beats.some((b) => !!b.take_id && !!this.hub.takeById(b.take_id)?.asset_id);
    setDisabled(this.playBtn, !any && playing() !== KEY);
    setTitle(this.playBtn, any ? 'Play the chosen takes in order' : 'Choose a take for a beat first');
    if (playing() !== KEY) setText(this.clock, `0.0 / ${secs(len)}`);
  }

  private paintBeat(n: HTMLElement, b: Beat, len: number): void {
    n.style.left = pct(b.start_ms, len);
    n.style.width = pct(b.end_ms - b.start_ms, len);
    setText(q(n, '.fs-audio-tl-num'), String(b.position + 1));
    setClass(n, 'is-silent', !spokenLine(b.line));
    setClass(n, 'is-selected', this.hub.st.selected === b.id);
    const t = b.take_id ? this.hub.takeById(b.take_id) : undefined;
    const bar = q(n, '.fs-audio-tl-take');
    setHidden(bar, !t);
    const win = b.end_ms - b.start_ms;
    setTitle(n, `Beat ${b.position + 1}, ${secs(b.start_ms)} to ${secs(b.end_ms)}${t ? `, take ${secs(t.duration_ms)}${t.overrun_ms > 0 ? `, ${secs(t.overrun_ms)} over` : ''}` : ''}`);
    if (!t || !win) return;
    const sp = spokenSpan(t);
    const startMs = sp.s;
    const spokeMs = Math.max(1, spokenMs(t));
    const spillMs = Math.max(0, startMs + spokeMs - win);
    bar.style.left = `${((startMs / win) * 100).toFixed(3)}%`;
    bar.style.width = `${((spokeMs / win) * 100).toFixed(3)}%`;
    setClass(bar, 'is-over', spillMs > 0);
    const spill = q(bar, '.fs-audio-tl-spill');
    setHidden(spill, spillMs <= 0);
    if (spillMs > 0) spill.style.width = `${((spillMs / spokeMs) * 100).toFixed(3)}%`;
  }

  private async start(): Promise<void> {
    const s = this.hub.st.script;
    if (!s) return;
    const run = ++this.run;
    claim(KEY, () => this.halt());
    setText(this.status, 'Loading the takes...');
    try {
      this.ac ??= new AudioContext();
      await this.ac.resume();
      const items: Array<{ at: number; buf: AudioBuffer }> = [];
      for (const b of sortedBeats(s)) {
        const t = b.take_id ? this.hub.takeById(b.take_id) : undefined;
        if (!t?.asset_id) continue;
        let buf = this.buffers.get(t.asset_id);
        if (!buf) {
          const res = await fetch(fileUrl(t.asset_id), { credentials: 'same-origin' });
          if (!res.ok) throw new Error('take');
          buf = await this.ac.decodeAudioData(await res.arrayBuffer());
          this.buffers.set(t.asset_id, buf);
        }
        items.push({ at: b.start_ms / 1000, buf });
      }
      if (run !== this.run || playing() !== KEY) return;
      const ac = this.ac;
      this.t0 = ac.currentTime + LEAD;
      this.sources = items.map((it) => {
        const src = ac.createBufferSource();
        src.buffer = it.buf;
        src.connect(ac.destination);
        src.start(this.t0 + it.at);
        return src;
      });
      if (this.video.src) { this.video.pause(); this.video.currentTime = 0; }
      setText(this.status, '');
      this.tick();
    } catch {
      if (run !== this.run) return;
      release(KEY);
      this.halt();
      setText(this.status, 'A take could not be loaded. Try again.');
    }
  }

  private tick = (): void => {
    const ac = this.ac;
    const s = this.hub.st.script;
    if (!ac || !s || playing() !== KEY) return;
    const len = s.length_ms / 1000;
    const pos = ac.currentTime - this.t0;
    if (pos >= len) { release(KEY); this.halt(); return; }
    if (pos >= 0 && this.video.src) {
      if (this.video.paused) void this.video.play().catch(() => undefined);
      if (Math.abs(this.video.currentTime - pos) > DRIFT && this.video.readyState >= 2) this.video.currentTime = pos;
    }
    const p = Math.max(0, pos);
    this.head.style.transform = `translateX(${(p / len) * this.track.clientWidth}px)`;
    setText(this.clock, `${p.toFixed(1)} / ${len.toFixed(1)} s`);
    this.raf = requestAnimationFrame(this.tick);
  };

  private halt(): void {
    this.run += 1;
    cancelAnimationFrame(this.raf);
    for (const src of this.sources) { try { src.stop(); } catch { continue; } }
    this.sources = [];
    this.video.pause();
    this.head.style.transform = 'translateX(0px)';
    const len = this.hub.st.script?.length_ms ?? 0;
    setText(this.clock, `0.0 / ${secs(len)}`);
    setText(this.status, '');
  }

  stop(): void { if (playing() === KEY) { release(KEY); } this.halt(); }

  forget(): void { this.buffers.clear(); }
}
