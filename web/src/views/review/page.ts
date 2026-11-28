import { api } from '../../api/client';
import { ROUTES, type Asset, type Beat, type Post, type Render, type Review, type Script, type Take, type Variant } from '../../api/types';
import { el, patchList, q, setClass, setHidden, setHtml, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { paintPlayer, playerBox, stopAll } from '../posts/media';
import { PLATFORM_ICON, STATUS_LABEL, ago, apps, copyText, emptyHtml, fileUrl, focus, isStatus, nameOf, platforms, ratio, rememberDetail, secs, sentence, sizeLabel, users } from '../posts/shared';
import { reviewActions } from './actions';
import { Comments, type Target } from './comments';

const REVIEW_LABEL: Record<Review['state'], string> = { open: 'Waiting', approved: 'Approved', changes_requested: 'Changes asked', withdrawn: 'Withdrawn' };
const REVIEW_ST: Record<Review['state'], string> = { open: 'in_review', approved: 'approved', changes_requested: 'changes', withdrawn: 'archived' };

function section(key: string, title: string, extra = ''): string {
  return `<section class="fs-section fs-review-sec" data-sec="${key}"><div class="fs-section-head"><h2 class="fs-section-title">${title}</h2>${extra}</div><p class="fs-note" data-k="note" role="status">Loading</p><div class="fs-review-sec-body"></div></section>`;
}

export class ReviewPage {
  readonly root: HTMLElement;
  readonly comments: Comments;
  private post: Post | null = null;
  private scripts: Script[] = [];
  private takes = new Map<string, Take>();
  private renders: Render[] = [];
  private readonly audio = new Audio();
  private playing = '';
  private seq = 0;
  postId = '';

  constructor(private readonly ctx: ViewContext, private readonly onExport: (postId: string) => void) {
    this.root = el(`<div class="fs-page fs-review-page" hidden>
  <div class="fs-posts-ed-top"><a class="fs-link" href="#/review">${icon('chevronLeft', 14)}Review queue</a><a class="fs-link" data-k="edit" href="#/posts">${icon('edit', 14)}Open in the editor</a></div>
  <div class="fs-page-head">
    <div><h1 class="fs-page-title" data-k="title">&nbsp;</h1><p class="fs-page-sub"><span class="fs-badge" data-k="status" hidden></span> <span data-k="sub"></span></p></div>
    <div class="fs-page-actions fs-review-actions">
      <button class="fs-btn" type="button" data-act="withdraw" hidden>Withdraw</button>
      <button class="fs-btn" type="button" data-act="changes" hidden>${icon('requestChanges', 14)}Request changes</button>
      <button class="fs-btn" type="button" data-act="approve" hidden>${icon('approve', 14)}Approve</button>
      <button class="fs-btn" type="button" data-act="request" hidden>${icon('review', 14)}Request review</button>
      <button class="fs-btn fs-btn-ghost" type="button" data-act="export">${icon('download', 14)}Export review file</button>
    </div>
  </div>
  <div class="fs-review-missing">${emptyHtml('review', 'This post is not here', 'It may have been deleted. Go back to the review queue to pick another one.', '<a class="fs-btn fs-btn-sm" href="#/review">Review queue</a>')}</div>
  <p class="fs-note is-error fs-review-error" role="alert" hidden></p>
  <div class="fs-review-cols">
    <div class="fs-review-main">
      <div class="fs-list fs-review-reviews" aria-label="Reviews"></div>
      ${section('clips', 'Clips')}
      ${section('caption', 'Caption', `<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-comment="post">${icon('comment', 14)}Comment</button>`)}
      ${section('variants', 'Variants')}
      ${section('vo', 'Voice-over')}
      ${section('renders', 'Renders')}
    </div>
    <aside class="fs-review-side"></aside>
  </div>
</div>`);
    q(this.root, '[data-sec="clips"] .fs-review-sec-body').append(el('<div class="fs-review-clips"></div>'));
    q(this.root, '[data-sec="caption"] .fs-review-sec-body').append(el('<p class="fs-review-text" data-k="caption"></p>'));
    q(this.root, '[data-sec="variants"] .fs-review-sec-body').append(el('<div class="fs-review-variants"></div>'));
    q(this.root, '[data-sec="vo"] .fs-review-sec-body').append(el('<div class="fs-review-scripts"></div>'));
    q(this.root, '[data-sec="renders"] .fs-review-sec-body').append(el('<div class="fs-review-clips" data-k="renders"></div>'));
    this.comments = new Comments(ctx);
    this.comments.label = (t) => this.targetLabel(t);
    this.comments.jump = (t) => this.jump(t);
    q(this.root, '.fs-review-side').append(this.comments.root);

    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (act === 'approve') void reviewActions.decide(ctx, this.postId, 'approved');
      else if (act === 'changes') void reviewActions.decide(ctx, this.postId, 'changes_requested');
      else if (act === 'withdraw') void reviewActions.decide(ctx, this.postId, 'withdrawn');
      else if (act === 'request') reviewActions.request(ctx, this.postId);
      else if (act === 'export') this.onExport(this.postId);
      const cm = t.closest<HTMLElement>('[data-comment]');
      if (cm?.dataset.comment) this.comments.focusComposer({ kind: cm.dataset.comment as Target['kind'], id: cm.dataset.id ?? '' });
      const playBtn = t.closest<HTMLElement>('[data-play]');
      if (playBtn?.dataset.play) this.toggle(playBtn.dataset.play);
      const copy = t.closest<HTMLElement>('[data-copy]');
      if (copy?.dataset.copy) void this.copyRead(copy.dataset.copy);
    });
    this.audio.addEventListener('ended', () => { this.playing = ''; this.paintPlay(); });
    this.audio.addEventListener('pause', () => { this.playing = ''; this.paintPlay(); });
    this.audio.addEventListener('error', () => { if (this.playing) ctx.toast('That take could not play. Its audio file may be missing.', 'error'); this.playing = ''; this.paintPlay(); });
  }

  show(postId: string): void {
    setHidden(this.root, false);
    if (postId !== this.postId) {
      this.stop();
      this.postId = postId;
      this.post = null;
      setText(q(this.root, '[data-k="title"]'), ' ');
      for (const n of Array.from(this.root.querySelectorAll<HTMLElement>('.fs-review-sec [data-k="note"]'))) { setText(n, 'Loading'); setHidden(n, false); }
    }
    (q(this.root, '[data-k="edit"]') as HTMLAnchorElement).href = `#/posts/${encodeURIComponent(postId)}`;
    this.comments.setPost(postId);
    void this.load();
  }

  hide(): void { setHidden(this.root, true); this.stop(); }

  stop(): void { this.audio.pause(); stopAll(this.root); }

  private note(sec: string, text: string): void {
    const n = q(this.root, `[data-sec="${sec}"] [data-k="note"]`);
    setText(n, text);
    setHidden(n, !text);
  }

  async load(): Promise<void> {
    const seq = ++this.seq;
    const id = encodeURIComponent(this.postId);
    const err = q(this.root, '.fs-review-error');
    try {
      const p = await api.get<Post>(`${ROUTES.posts}/${id}`);
      if (seq !== this.seq) return;
      rememberDetail(p);
      this.post = p;
      setHidden(q(this.root, '.fs-review-missing .fs-empty'), true);
      setHidden(q(this.root, '.fs-review-cols'), false);
      setHidden(err, true);
      focus.status = focus.view === 'review' && focus.postId === p.id ? p.status : focus.status;
      void this.paintPost(p);
    } catch (e) {
      if (seq !== this.seq) return;
      if (isStatus(e, 404)) { this.post = null; for (const b of Array.from(this.root.querySelectorAll<HTMLElement>('.fs-review-actions [data-act]'))) if (b.dataset.act !== 'export') setHidden(b, true); setHidden(q(this.root, '[data-k="status"]'), true); setText(q(this.root, '[data-k="sub"]'), ''); setHidden(q(this.root, '.fs-review-missing .fs-empty'), false); setHidden(q(this.root, '.fs-review-cols'), true); setText(q(this.root, '[data-k="title"]'), 'Post not found'); return; }
      setText(err, `The post could not load. ${sentence(e)}`);
      setHidden(err, false);
      return;
    }
    void this.loadReviews();
    void this.loadVoice();
    void this.loadRenders();
  }

  async loadReviews(): Promise<void> {
    const list = await reviewActions.load(this.postId);
    const people = await users();
    patchList(q(this.root, '.fs-review-reviews'), [...list].reverse(), {
      key: (r) => r.id,
      create: () => el('<div class="fs-row"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-mono"></span><span class="fs-badge"></span></span></div>'),
      update: () => undefined,
    });
    for (const r of list) {
      const n = q(this.root, `.fs-review-reviews [data-key="${CSS.escape(r.id)}"]`);
      const who = nameOf(people, r.reviewer_id);
      setText(q(n, '.fs-row-avatar'), who.charAt(0).toUpperCase());
      setText(q(n, '.fs-row-title'), `${who}${r.reviewer_id === this.ctx.user.user_id ? ' (you)' : ''}, asked by ${nameOf(people, r.requested_by)}`);
      setText(q(n, '.fs-row-sub'), r.note || 'No note');
      setText(q(n, '.fs-row-meta .fs-mono'), ago(r.decided_at || r.created_at));
      const b = q(n, '.fs-badge');
      if (b.dataset.st !== REVIEW_ST[r.state]) b.dataset.st = REVIEW_ST[r.state];
      setText(b, REVIEW_LABEL[r.state]);
    }
    this.paintActions();
  }

  paintActions(): void {
    if (!this.post) return;
    const st = this.post.status;
    setHidden(q(this.root, '[data-act="request"]'), !(st === 'draft' || st === 'in_review'));
    setHidden(q(this.root, '[data-act="approve"]'), !reviewActions.toAnswer(this.ctx, this.postId));
    setHidden(q(this.root, '[data-act="changes"]'), !reviewActions.toAnswer(this.ctx, this.postId));
    setHidden(q(this.root, '[data-act="withdraw"]'), !reviewActions.toWithdraw(this.ctx, this.postId));
    this.ctx.refreshChrome();
  }

  private async paintPost(p: Post): Promise<void> {
    const appList = await apps();
    setText(q(this.root, '[data-k="title"]'), p.title || 'Untitled post');
    if (focus.view === 'review') this.ctx.setTitle(p.title || 'Review');
    const badge = q(this.root, '[data-k="status"]');
    setHidden(badge, false);
    if (badge.dataset.st !== p.status) badge.dataset.st = p.status;
    setText(badge, STATUS_LABEL[p.status]);
    setText(q(this.root, '[data-k="sub"]'), [appList.find((a) => a.id === p.app_id)?.name ?? p.app_id, p.series, `edited ${ago(p.updated_at)}`].filter(Boolean).join(' · '));
    this.paintActions();

    const clips = (p.assets ?? []).filter((a) => a.kind !== 'audio');
    patchList(q(this.root, '[data-sec="clips"] .fs-review-clips'), clips, {
      key: (a) => a.id,
      create: (a) => { const n = this.media(); this.paintMedia(n, a, a.id, sizeLabel(a), a.kind === 'video' ? secs(a.duration_ms) : 'Still'); return n; },
      update: (n, a) => this.paintMedia(n, a, a.id, sizeLabel(a), a.kind === 'video' ? secs(a.duration_ms) : 'Still'),
    });
    this.note('clips', clips.length ? '' : 'This post has no clips yet.');

    setText(q(this.root, '[data-k="caption"]'), p.caption);
    this.note('caption', p.caption.trim() ? '' : 'No caption yet.');

    const specs = await platforms();
    const vs = p.variants ?? [];
    patchList(q(this.root, '.fs-review-variants'), vs, {
      key: (v) => v.id,
      create: () => el(`<article class="fs-panel fs-review-var"><div class="fs-panel-head"><span class="fs-panel-title" data-k="name"></span><span class="fs-panel-count" data-k="label"></span><div class="fs-panel-tools"><span class="fs-posts-count fs-mono"></span><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-comment="variant">${icon('comment', 14)}Comment</button></div></div><div class="fs-group-body"><p class="fs-review-text" data-k="body"></p><p class="fs-review-link fs-mono" data-k="link"></p></div></article>`),
      update: () => undefined,
    });
    for (const v of vs) this.paintVariant(v, specs.find((s) => s.id === v.platform)?.name ?? v.platform, specs.find((s) => s.id === v.platform)?.text_limit ?? 0);
    this.note('variants', vs.length ? '' : 'No variants yet.');
    this.comments.repaint();
  }

  private paintVariant(v: Variant, name: string, specLimit: number): void {
    const n = q(this.root, `.fs-review-variants [data-key="${CSS.escape(v.id)}"]`);
    n.dataset.target = `variant:${v.id}`;
    n.tabIndex = -1;
    setText(q(n, '[data-k="name"]'), name);
    setText(q(n, '[data-k="label"]'), v.label);
    setText(q(n, '[data-k="body"]'), v.body);
    setText(q(n, '[data-k="link"]'), v.link);
    setHidden(q(n, '[data-k="link"]'), !v.link);
    const lim = v.limit || specLimit;
    const c = q(n, '.fs-posts-count');
    setText(c, lim ? `${v.count} / ${lim}` : String(v.count));
    setClass(c, 'is-warn', !!lim && v.count <= lim && v.count >= lim * 0.9);
    setClass(c, 'is-over', !!lim && v.count > lim);
    setTitle(c, lim && v.count > lim ? `${v.count - lim} over the limit` : 'Characters');
    const cm = q(n, '[data-comment]');
    cm.dataset.id = v.id;
    cm.setAttribute('aria-label', `Comment on the ${name} variant`);
  }

  private media(): HTMLElement {
    const n = el('<figure class="fs-posts-clip"><figcaption class="fs-posts-clip-meta"><span class="fs-posts-clip-name"></span><span class="fs-posts-clip-facts"><span class="fs-format" data-k="size"></span><span class="fs-mono" data-k="dur"></span></span></figcaption></figure>');
    n.prepend(playerBox());
    return n;
  }

  private paintMedia(n: HTMLElement, a: Asset | undefined, assetId: string, size: string, dur: string): void {
    paintPlayer(q(n, '.fs-posts-player'), assetId, a ? ratio(a) : '16 / 9', a?.name ?? size, a?.kind ?? 'video');
    setText(q(n, '.fs-posts-clip-name'), a?.name ?? size);
    setText(q(n, '[data-k="size"]'), size);
    setText(q(n, '[data-k="dur"]'), dur);
  }

  async loadVoice(): Promise<void> {
    const id = encodeURIComponent(this.postId);
    try {
      const [s, t] = await Promise.all([
        api.get<{ scripts: Script[] }>(`${ROUTES.scripts}?post_id=${id}`),
        api.get<{ takes: Take[] }>(`${ROUTES.voice}/takes?post_id=${id}&kind=voice`).then((r) => r.takes).catch(() => null),
      ]);
      this.scripts = s.scripts;
      if (t) this.takes = new Map(t.map((x) => [x.id, x]));
      this.paintScripts(t === null);
    } catch (e) {
      this.note('vo', isStatus(e, 404) ? 'Scripts are not available on this server yet.' : `The voice-over could not load. ${sentence(e)}`);
    }
  }

  private paintScripts(noTakes: boolean): void {
    const host = q(this.root, '.fs-review-scripts');
    patchList(host, this.scripts, {
      key: (s) => s.id,
      create: () => el(`<div class="fs-review-script"><h3 class="fs-review-script-title"></h3><p class="fs-note" data-k="facts"></p>
  <div class="fs-review-beats" role="table" aria-label="Timed beats"><div class="fs-review-beat is-head" role="row"><span role="columnheader">Time</span><span role="columnheader">On screen</span><span role="columnheader">VO line</span><span role="columnheader">Chosen take</span><span role="columnheader"><span class="fs-review-sr">Comment</span></span></div><div class="fs-review-beat-rows" role="rowgroup"></div></div>
  <div class="fs-review-read"><div class="fs-review-read-head"><span class="fs-review-read-title">Full read</span><button class="fs-btn fs-btn-sm" type="button" data-copy="">${icon('copy', 14)}Copy</button></div><pre class="fs-review-read-text"></pre></div></div>`),
      update: () => undefined,
    });
    let over = 0, voiced = 0, total = 0;
    for (const s of this.scripts) {
      const n = q(host, `[data-key="${CSS.escape(s.id)}"]`);
      setText(q(n, '.fs-review-script-title'), [s.number && `Script ${s.number}`, s.title].filter(Boolean).join(' · '));
      const lines = s.beats.filter((b) => b.line.trim());
      const v = lines.filter((b) => b.take_id).length;
      const o = lines.filter((b) => (this.takes.get(b.take_id)?.overrun_ms ?? 0) > 0).length;
      voiced += v; over += o; total += lines.length;
      setText(q(n, '[data-k="facts"]'), `${secs(s.length_ms)} long · ${v} of ${lines.length} lines voiced${o ? ` · ${o} run long` : ''}${noTakes ? ' · takes are not available on this server yet' : ''} · ${s.status}`);
      patchList(q(n, '.fs-review-beat-rows'), s.beats, {
        key: (b) => b.id,
        create: () => el(`<div class="fs-review-beat" role="row" tabindex="-1"><span class="fs-mono" role="cell" data-k="time"></span><span role="cell" data-k="screen"></span><span role="cell" data-k="line"></span><span role="cell" class="fs-review-take" data-k="take"><button class="fs-icon-btn is-sm" type="button" data-play="">${icon('play', 14)}</button><span class="fs-mono" data-k="dur"></span><span class="fs-badge" data-st="changes" data-k="over" hidden></span></span><span role="cell"><button class="fs-icon-btn is-sm" type="button" data-comment="beat">${icon('comment', 14)}</button></span></div>`),
        update: () => undefined,
      });
      s.beats.forEach((b, i) => this.paintBeat(q(n, `.fs-review-beat-rows [data-key="${CSS.escape(b.id)}"]`), b, i));
      setText(q(n, '.fs-review-read-text'), s.full_read);
      q(n, '[data-copy]').dataset.copy = s.id;
    }
    const sec = q(this.root, '[data-sec="vo"] .fs-section-head');
    let badge = sec.querySelector<HTMLElement>('.fs-badge');
    if (!badge) { badge = el('<span class="fs-badge"></span>'); sec.append(badge); }
    setText(badge, total ? `${voiced} of ${total} voiced${over ? `, ${over} long` : ''}` : 'No lines');
    if (badge.dataset.st !== (over ? 'changes' : voiced === total && total ? 'ready' : 'draft')) badge.dataset.st = over ? 'changes' : voiced === total && total ? 'ready' : 'draft';
    this.note('vo', this.scripts.length ? '' : 'No script for this post yet.');
    this.paintPlay();
    this.comments.repaint();
  }

  private paintBeat(n: HTMLElement, b: Beat, i: number): void {
    n.dataset.target = `beat:${b.id}`;
    setText(q(n, '[data-k="time"]'), `${(b.start_ms / 1000).toFixed(1)} to ${(b.end_ms / 1000).toFixed(1)}`);
    setText(q(n, '[data-k="screen"]'), b.on_screen);
    setText(q(n, '[data-k="line"]'), b.line || 'No voice-over');
    setClass(q(n, '[data-k="line"]'), 'is-none', !b.line);
    const t = b.take_id ? this.takes.get(b.take_id) : undefined;
    const play = q<HTMLButtonElement>(n, '[data-play]');
    play.dataset.play = t?.asset_id ?? '';
    setHidden(play, !t?.asset_id);
    play.setAttribute('aria-label', `Play the take for beat ${i + 1}`);
    setText(q(n, '[data-k="dur"]'), t ? secs(t.duration_ms) : b.line ? (b.take_id ? 'Chosen' : 'No take yet') : '');
    const over = q(n, '[data-k="over"]');
    setHidden(over, !(t && t.overrun_ms > 0));
    if (t && t.overrun_ms > 0) { setText(over, `${secs(t.overrun_ms)} long`); setTitle(over, `The take runs ${secs(t.overrun_ms)} past the end of the beat.`); }
    setClass(n, 'is-over', !!t && t.overrun_ms > 0);
    const cm = q(n, '[data-comment]');
    if (t) { cm.dataset.comment = 'take'; cm.dataset.id = t.id; cm.setAttribute('aria-label', `Comment on the take for beat ${i + 1}`); }
    else { cm.dataset.comment = 'beat'; cm.dataset.id = b.id; cm.setAttribute('aria-label', `Comment on beat ${i + 1}`); }
    setTitle(cm, 'Comment');
  }

  private toggle(assetId: string): void {
    if (this.playing === assetId) { this.audio.pause(); return; }
    stopAll(this.root);
    this.playing = assetId;
    this.audio.src = fileUrl(assetId);
    void this.audio.play().catch(() => undefined);
    this.paintPlay();
  }

  private paintPlay(): void {
    for (const b of Array.from(this.root.querySelectorAll<HTMLButtonElement>('[data-play]'))) {
      const on = !!b.dataset.play && b.dataset.play === this.playing;
      setHtml(b, icon(on ? 'pause' : 'play', 14), on ? 'pause' : 'play');
      b.setAttribute('aria-pressed', String(on));
      setClass(b, 'is-active', on);
    }
  }

  private async copyRead(scriptId: string): Promise<void> {
    const s = this.scripts.find((x) => x.id === scriptId);
    if (!s) return;
    this.ctx.toast((await copyText(s.full_read)) ? 'The full read is copied.' : 'The browser did not allow copying. Select the text and copy it by hand.', 'info');
  }

  async loadRenders(): Promise<void> {
    try {
      const r = await api.get<{ renders: Render[] }>(`${ROUTES.render}/posts/${encodeURIComponent(this.postId)}`);
      this.renders = r.renders;
    } catch (e) {
      this.note('renders', isStatus(e, 404) ? 'Renders are not available on this server yet.' : `The renders could not load. ${sentence(e)}`);
      return;
    }
    const assets = new Map((this.post?.assets ?? []).map((a) => [a.id, a]));
    const latest = new Map<string, Render>();
    for (const r of this.renders) latest.set(r.source_asset_id, r);
    const rows = [...latest.values()];
    patchList(q(this.root, '[data-k="renders"]'), rows, {
      key: (r) => r.source_asset_id,
      create: (r) => { const n = this.media(); n.append(el('<span class="fs-badge"></span>')); this.paintRender(n, r, assets.get(r.source_asset_id)); return n; },
      update: (n, r) => this.paintRender(n, r, assets.get(r.source_asset_id)),
    });
    this.note('renders', rows.length ? '' : 'Nothing has been rendered for this post yet.');
    this.comments.repaint();
  }

  private paintRender(n: HTMLElement, r: Render, src: Asset | undefined): void {
    const size = src ? sizeLabel(src) : 'Clip';
    this.paintMedia(n, src, r.status === 'ready' ? r.output_asset_id : '', size, r.error || (r.finished_at ? `Finished ${ago(r.finished_at)}` : `Started ${ago(r.created_at)}`));
    n.dataset.target = `render:${r.id}`;
    n.tabIndex = -1;
    const b = n.querySelector<HTMLElement>(':scope > .fs-badge');
    if (b) { b.dataset.st = r.status === 'pending' ? 'queued' : r.status; setText(b, r.status === 'ready' ? 'Ready' : r.status === 'failed' ? 'Failed' : r.status === 'running' ? 'Rendering' : 'Waiting'); }
  }

  private targetLabel(t: Target): string {
    if (t.kind === 'post') return 'On the post';
    if (t.kind === 'variant') { const v = this.post?.variants?.find((x) => x.id === t.id); return v ? `On ${PLATFORM_ICON[v.platform] ?? v.platform}${v.label ? ` · ${v.label}` : ''}` : 'On a variant'; }
    const beatAt = (pred: (b: Beat) => boolean): string => { for (const s of this.scripts) { const i = s.beats.findIndex(pred); if (i >= 0) return `${i + 1}`; } return ''; };
    if (t.kind === 'beat') { const n = beatAt((b) => b.id === t.id); return n ? `On beat ${n}` : 'On a beat'; }
    if (t.kind === 'take') { const n = beatAt((b) => b.take_id === t.id); return n ? `On the take for beat ${n}` : 'On a take'; }
    const r = this.renders.find((x) => x.id === t.id);
    const a = r ? this.post?.assets?.find((x) => x.id === r.source_asset_id) : undefined;
    return a ? `On the ${sizeLabel(a)} render` : 'On a render';
  }

  private jump(t: Target): void {
    const key = t.kind === 'take' ? (() => { for (const s of this.scripts) { const b = s.beats.find((x) => x.take_id === t.id); if (b) return `beat:${b.id}`; } return ''; })() : `${t.kind}:${t.id}`;
    const n = key ? this.root.querySelector<HTMLElement>(`[data-target="${CSS.escape(key)}"]`) : null;
    if (!n) { this.ctx.toast('That part of the post is no longer here.'); return; }
    n.scrollIntoView({ block: 'center' });
    n.focus({ preventScroll: true });
  }

  onTake(t: Take): void { if (t.post_id === this.postId) void this.loadVoice(); }
  onRender(r: Render): void { if (r.post_id === this.postId) void this.loadRenders(); }
}
