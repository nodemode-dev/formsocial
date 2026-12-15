import { onAndroid, saveUrlFile } from '../../android';
import type { Asset, Job } from '../../api/types';
import { ROUTES } from '../../api/types';
import { el, patchList, q, setClass, setDisabled, setHidden, setStyleVar, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { clipsOf, errText, fileUrl, load, secs, type RenderRow } from './data';
import { guardMedia } from './player';
import type { Hub } from './state';

const STATE: Record<RenderRow['status'], { st: string; label: string }> = {
  pending: { st: 'queued', label: 'Waiting' }, running: { st: 'running', label: 'Rendering' }, ready: { st: 'ready', label: 'Ready' }, failed: { st: 'failed', label: 'Failed' },
};

interface Item { clip: Asset; r: RenderRow | undefined }

export class Renders {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly msg: HTMLElement;
  private readonly all: HTMLButtonElement;
  private readonly fmcPaths = new Map<string, string>();

  constructor(private readonly hub: Hub) {
    this.root = el(`<section class="fs-section fs-audio-renders">
  <div class="fs-section-head"><h2 class="fs-section-title">Renders</h2><div class="fs-section-tools"><button class="fs-btn" type="button" data-act="all">${icon('film', 14)}Render every size</button></div></div>
  <p class="fs-note fs-audio-render-msg"></p>
  <div class="fs-audio-render-grid"></div>
  <div class="fs-empty is-compact"><span class="fs-empty-icon">${icon('film', 18)}</span><span class="fs-empty-title">This post has no video clips</span><span class="fs-empty-note">Clips come from the social folder import.</span></div>
</section>`);
    this.list = q(this.root, '.fs-audio-render-grid');
    this.msg = q(this.root, '.fs-audio-render-msg');
    this.all = q<HTMLButtonElement>(this.root, '[data-act="all"]');
    this.all.addEventListener('click', () => void this.renderAll());
    this.list.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const saveLink = onAndroid() ? t.closest<HTMLAnchorElement>('a[data-k]') : null;
      if (saveLink) { e.preventDefault(); void saveUrlFile(saveLink.getAttribute('href') ?? '', saveLink.download); return; }
      const card = t.closest<HTMLElement>('.fs-audio-render');
      const clip = card?.dataset.key ?? '';
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (!clip || !act) return;
      if (act === 'one') void this.renderOne(clip);
      if (act === 'fmc') void this.fmc(clip, card as HTMLElement);
    });
  }

  private say(text: string, bad = false): void { setText(this.msg, text); setClass(this.msg, 'is-error', bad); }

  async renderAll(): Promise<void> {
    const post = this.hub.st.post;
    if (!post) return;
    setDisabled(this.all, true);
    try {
      const out = await load.renderAll(post.id);
      for (const j of out.jobs) this.hub.st.jobs.set(j.id, j);
      this.say(out.error ? out.error : `${out.jobs.length} ${out.jobs.length === 1 ? 'size is' : 'sizes are'} rendering.`, !!out.error);
      this.msg.dataset.kind = out.error ? '' : 'busy';
      this.hub.refreshRenders();
    } catch (e) {
      this.say(errText(e), true);
      this.hub.rememberFailure(() => this.renderAll());
    } finally { this.paint(); }
  }

  private async renderOne(clip: string): Promise<void> {
    const post = this.hub.st.post;
    if (!post) return;
    try {
      const j = await load.renderOne(post.id, clip);
      this.hub.st.jobs.set(j.id, j);
      this.say('');
      this.hub.refreshRenders();
    } catch (e) {
      this.say(errText(e), true);
      this.hub.rememberFailure(() => this.renderOne(clip));
    }
    this.paint();
  }

  private async fmc(clip: string, card: HTMLElement): Promise<void> {
    const post = this.hub.st.post;
    if (!post) return;
    const line = q(card, '.fs-audio-fmc');
    setText(line, 'Writing the FormCut project...');
    try {
      const out = await load.fmc(post.id, clip);
      this.fmcPaths.set(clip, out.path);
      this.paint();
    } catch (e) { setText(line, errText(e)); }
  }

  private jobFor(renderId: string): Job | undefined {
    for (const j of this.hub.st.jobs.values()) if (j.kind === 'render.asset' && (j.status === 'running' || j.status === 'queued') && j.payload.includes(renderId)) return j;
    return undefined;
  }

  paint(): void {
    const st = this.hub.st;
    const clips = clipsOf(st.post);
    const items: Item[] = clips.map((clip) => ({ clip, r: st.renders.find((r) => r.source_asset_id === clip.id) }));
    patchList(this.list, items, {
      key: (x) => x.clip.id,
      create: (x) => {
        const n = el(`<div class="fs-panel fs-audio-render">
  <div class="fs-panel-head"><span class="fs-panel-title"><span class="fs-format"></span><span class="fs-audio-render-name"></span></span><span></span><div class="fs-panel-tools"><span class="fs-badge"></span></div></div>
  <div class="fs-group-body">
    <div class="fs-audio-render-box"><video controls preload="metadata" playsinline></video><span class="fs-note fs-audio-render-none"></span></div>
    <div class="fs-audio-render-job"><span class="fs-audio-job-text"></span><span class="fs-meter" role="presentation"><span></span></span></div>
    <div class="fs-audio-render-links">
      <button class="fs-btn fs-btn-sm" type="button" data-act="one">Render this size</button>
      <a class="fs-btn fs-btn-sm fs-btn-ghost" data-k="dl" download>${icon('download', 14)}Video</a>
      <a class="fs-btn fs-btn-sm fs-btn-ghost" data-k="vtt" download>VTT</a>
      <a class="fs-btn fs-btn-sm fs-btn-ghost" data-k="srt" download>SRT</a>
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="fmc">${icon('scissors', 14)}Edit in FormCut</button>
    </div>
    <p class="fs-note fs-audio-fmc"></p>
  </div>
</div>`);
        guardMedia(q<HTMLVideoElement>(n, 'video'), `render:${x.clip.id}`);
        this.paintItem(n, x);
        return n;
      },
      update: (n, x) => this.paintItem(n, x),
    });
    setHidden(q(this.root, '.fs-empty'), clips.length > 0 || !st.post);
    const tool = st.tooling;
    const busy = items.some((x) => x.r && (x.r.status === 'pending' || x.r.status === 'running'));
    setDisabled(this.all, !st.post || !clips.length || (tool !== null && !tool.ready) || busy);
    if (tool && !tool.ready) this.say(tool.message || 'ffmpeg is not installed, so videos cannot be rendered.', true);
    else if (!busy && this.msg.dataset.kind === 'busy') { this.msg.dataset.kind = ''; this.say(''); }
  }

  private paintItem(n: HTMLElement, x: Item): void {
    const r = x.r;
    setText(q(n, '.fs-format'), (x.clip.aspect || '').toUpperCase());
    setText(q(n, '.fs-audio-render-name'), `${x.clip.name} · ${secs(x.clip.duration_ms)}`);
    const badge = q(n, '.fs-badge');
    const s = r ? STATE[r.status] : { st: 'unchecked', label: 'Not rendered' };
    badge.dataset.st = s.st;
    setText(badge, s.label);
    const box = q(n, '.fs-audio-render-box');
    box.style.aspectRatio = x.clip.width && x.clip.height ? `${x.clip.width} / ${x.clip.height}` : '';
    const video = q<HTMLVideoElement>(n, 'video');
    const ready = r?.status === 'ready' && !!r.output_asset_id;
    const src = ready ? fileUrl(r.output_asset_id) : '';
    if (video.dataset.src !== src) {
      video.dataset.src = src;
      if (src) { video.src = src; } else { video.pause(); video.removeAttribute('src'); video.load(); }
    }
    setHidden(video, !ready);
    const none = q(n, '.fs-audio-render-none');
    setHidden(none, ready);
    setText(none, r?.status === 'failed' ? (r.error || 'The render failed.') : r ? 'The video shows here when the render is ready.' : 'Not rendered yet.');
    setClass(none, 'is-error', r?.status === 'failed');
    const j = r ? this.jobFor(r.id) : undefined;
    const jobLine = q(n, '.fs-audio-render-job');
    setClass(jobLine, 'is-on', !!j || r?.status === 'running' || r?.status === 'pending');
    setText(q(jobLine, '.fs-audio-job-text'), j ? (j.note || 'Waiting to start') : r?.status === 'running' ? 'Rendering' : r?.status === 'pending' ? 'Waiting to start' : '');
    setStyleVar(q(jobLine, '.fs-meter'), '--fs-meter', `${Math.round((j?.progress ?? 0) * 100)}%`);
    const link = (k: string, href: string, name: string): void => {
      const a = q<HTMLAnchorElement>(n, `[data-k="${k}"]`);
      setHidden(a, !href);
      if (href && a.getAttribute('href') !== href) { a.href = href; a.download = name; }
    };
    const base = x.clip.name.replace(/\.[^.]+$/, '');
    link('dl', src, `${base}-vo.mp4`);
    link('vtt', ready ? `${ROUTES.render}/renders/${encodeURIComponent(r.id)}/subtitles.vtt` : '', `${base}.vtt`);
    link('srt', ready ? `${ROUTES.render}/renders/${encodeURIComponent(r.id)}/subtitles.srt` : '', `${base}.srt`);
    const busy = r?.status === 'pending' || r?.status === 'running';
    const tool = this.hub.st.tooling;
    setDisabled(q<HTMLButtonElement>(n, '[data-act="one"]'), busy || (tool !== null && !tool.ready));
    setText(q(n, '[data-act="one"]'), r ? 'Render again' : 'Render this size');
    const path = this.fmcPaths.get(x.clip.id);
    if (path) setText(q(n, '.fs-audio-fmc'), `FormCut project written to ${path}. This hand-off has not been tried in FormCut yet.`);
  }
}
