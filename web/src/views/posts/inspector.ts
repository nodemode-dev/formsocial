import { api } from '../../api/client';
import { ROUTES, type Comment, type Post, type Render, type Review, type Script, type Take } from '../../api/types';
import { el, patchList, q, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { ago, isStatus, nameOf, secs, sentence, sizeLabel, users } from './shared';

const REVIEW_LABEL: Record<Review['state'], string> = { open: 'Open', approved: 'Approved', changes_requested: 'Changes asked', withdrawn: 'Withdrawn' };
const RENDER_LABEL: Record<Render['status'], string> = { pending: 'Waiting', running: 'Rendering', ready: 'Ready', failed: 'Failed' };
const RENDER_ST: Record<Render['status'], string> = { pending: 'queued', running: 'running', ready: 'ready', failed: 'failed' };

function group(key: string, title: string, ic: Parameters<typeof icon>[0], link: string): string {
  return `<section class="fs-group fs-posts-ig" data-g="${key}"><div class="fs-panel-head"><span class="fs-panel-title">${icon(ic, 14)}${title}</span><span class="fs-panel-count" data-k="count"></span><div class="fs-panel-tools"><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-go="${key}">${link}</button></div></div><div class="fs-group-body"><p class="fs-note" data-k="note">Loading</p><div class="fs-posts-ig-body"></div></div></section>`;
}

export class PostInspector {
  private readonly root: HTMLElement;
  private postId = '';
  private scriptId = '';
  private seq = 0;

  constructor(host: HTMLElement, ctx: ViewContext) {
    this.root = el(`<div class="fs-posts-insp">
  <div class="fs-empty is-compact" data-k="none"><span class="fs-empty-icon">${icon('inspector', 18)}</span><span class="fs-empty-title">No post open</span><span class="fs-empty-note">Open a post to see its script, renders and reviews here.</span></div>
  <div class="fs-posts-insp-groups" hidden>
    ${group('script', 'Script', 'mic', 'Open in Audio')}
    ${group('renders', 'Renders', 'film', 'Open in Audio')}
    ${group('review', 'Review', 'review', 'Open review')}
  </div>
</div>`);
    host.append(this.root);
    q(this.root, '[data-g="script"] .fs-posts-ig-body').append(el('<dl class="fs-kv"><dt>Voiced</dt><dd data-k="voiced"></dd><dt>Overruns</dt><dd data-k="over"></dd><dt>Length</dt><dd data-k="len"></dd><dt>State</dt><dd data-k="state"></dd></dl>'));
    q(this.root, '[data-g="renders"] .fs-posts-ig-body').append(el('<div class="fs-list" data-list="renders"></div>'));
    q(this.root, '[data-g="review"] .fs-posts-ig-body').append(el('<div class="fs-list" data-list="reviews"></div>'), el('<p class="fs-note" data-k="comments"></p>'));
    this.root.addEventListener('click', (e) => {
      const g = (e.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
      if (!g || !this.postId) return;
      if (g === 'review') ctx.go('review', this.postId); else if (this.scriptId) ctx.go('audio', this.scriptId); else ctx.go('audio');
    });
  }

  set(post: Post | null): void {
    const id = post?.id ?? '';
    setHidden(q(this.root, '[data-k="none"]'), !!id);
    setHidden(q(this.root, '.fs-posts-insp-groups'), !id);
    if (!post) { this.postId = ''; return; }
    const changed = id !== this.postId;
    this.postId = id;
    if (changed) for (const n of Array.from(this.root.querySelectorAll<HTMLElement>('[data-k="note"]'))) { setText(n, 'Loading'); setHidden(n, false); }
    void this.load(post);
  }

  refresh(post: Post | null): void { if (post && post.id === this.postId) void this.load(post); }

  private note(g: string, text: string): void {
    const n = q(this.root, `[data-g="${g}"] [data-k="note"]`);
    setText(n, text);
    setHidden(n, !text);
    setHidden(q(this.root, `[data-g="${g}"] .fs-posts-ig-body`), !!text);
  }

  private async load(post: Post): Promise<void> {
    const seq = ++this.seq;
    const id = encodeURIComponent(post.id);
    const [scripts, takes, renders, reviews, comments, people] = await Promise.all([
      api.get<{ scripts: Script[] }>(`${ROUTES.scripts}?post_id=${id}`).then((r) => r.scripts, (e: unknown) => e),
      api.get<{ takes: Take[] }>(`${ROUTES.voice}/takes?post_id=${id}&kind=voice`).then((r) => r.takes, () => [] as Take[]),
      api.get<{ renders: Render[] }>(`${ROUTES.render}/posts/${id}`).then((r) => r.renders, (e: unknown) => e),
      api.get<{ reviews: Review[] }>(`${ROUTES.review}/posts/${id}`).then((r) => r.reviews, (e: unknown) => e),
      api.get<{ comments: Comment[] }>(`${ROUTES.review}/posts/${id}/comments`).then((r) => r.comments, () => [] as Comment[]),
      users(),
    ]);
    if (seq !== this.seq) return;
    const why = (e: unknown, what: string): string => isStatus(e, 404) ? `${what} is not available on this server yet.` : `${what} could not load. ${sentence(e)}`;

    this.scriptId = Array.isArray(scripts) ? (scripts as Script[])[0]?.id ?? '' : '';
    if (!Array.isArray(scripts)) this.note('script', why(scripts, 'The script'));
    else if (!scripts.length) { this.note('script', 'No script yet. Write or import one in Audio.'); setText(q(this.root, '[data-g="script"] [data-k="count"]'), ''); }
    else {
      const byId = new Map(takes.map((t) => [t.id, t]));
      const beats = scripts.flatMap((s) => s.beats).filter((b) => b.line.trim());
      const voiced = beats.filter((b) => b.take_id).length;
      const over = beats.filter((b) => (byId.get(b.take_id)?.overrun_ms ?? 0) > 0).length;
      const r = q(this.root, '[data-g="script"]');
      setText(q(r, '[data-k="count"]'), scripts.length > 1 ? `${scripts.length} scripts` : '');
      setText(q(r, '[data-k="voiced"]'), `${voiced} of ${beats.length} beats`);
      setText(q(r, '[data-k="over"]'), over ? `${over} ${over === 1 ? 'beat runs' : 'beats run'} long` : 'None');
      setText(q(r, '[data-k="len"]'), secs(scripts.reduce((n, s) => n + s.length_ms, 0)));
      setText(q(r, '[data-k="state"]'), scripts.map((s) => s.status).join(', '));
      this.note('script', '');
    }

    if (!Array.isArray(renders)) this.note('renders', why(renders, 'The render list'));
    else {
      const assets = new Map((post.assets ?? []).map((a) => [a.id, a]));
      const latest = new Map<string, Render>();
      for (const rd of renders) latest.set(rd.source_asset_id, rd);
      const rows = [...latest.values()];
      setText(q(this.root, '[data-g="renders"] [data-k="count"]'), rows.length ? String(rows.length) : '');
      patchList(q(this.root, '[data-list="renders"]'), rows, {
        key: (r) => r.source_asset_id,
        create: () => el(`<div class="fs-row"><span class="fs-row-icon">${icon('film', 16)}</span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-badge"></span></div>`),
        update: () => undefined,
      });
      for (const r of rows) {
        const n = q(this.root, `[data-list="renders"] [data-key="${CSS.escape(r.source_asset_id)}"]`);
        const a = assets.get(r.source_asset_id);
        setText(q(n, '.fs-row-title'), a ? sizeLabel(a) : 'Clip');
        setText(q(n, '.fs-row-sub'), r.error || (r.finished_at ? `Finished ${ago(r.finished_at)}` : `Started ${ago(r.created_at)}`));
        const b = q(n, '.fs-badge');
        b.dataset.st = RENDER_ST[r.status];
        setText(b, RENDER_LABEL[r.status]);
      }
      this.note('renders', rows.length ? '' : 'Nothing rendered yet.');
    }

    if (!Array.isArray(reviews)) this.note('review', why(reviews, 'The reviews'));
    else {
      const open = comments.filter((c) => !c.resolved && !c.parent_id).length;
      setText(q(this.root, '[data-g="review"] [data-k="count"]'), reviews.filter((r) => r.state === 'open').length ? `${reviews.filter((r) => r.state === 'open').length} open` : '');
      const rows = [...(reviews as Review[])].reverse().slice(0, 4);
      patchList(q(this.root, '[data-list="reviews"]'), rows, {
        key: (r) => r.id,
        create: () => el('<div class="fs-row"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-badge"></span></div>'),
        update: () => undefined,
      });
      for (const r of rows) {
        const n = q(this.root, `[data-list="reviews"] [data-key="${CSS.escape(r.id)}"]`);
        const who = nameOf(people, r.reviewer_id);
        setText(q(n, '.fs-row-avatar'), who.charAt(0).toUpperCase());
        setText(q(n, '.fs-row-title'), who);
        setText(q(n, '.fs-row-sub'), r.note || `Asked ${ago(r.created_at)}`);
        const b = q(n, '.fs-badge');
        b.dataset.st = r.state === 'open' ? 'in_review' : r.state === 'changes_requested' ? 'changes' : r.state === 'approved' ? 'approved' : 'archived';
        setText(b, REVIEW_LABEL[r.state]);
      }
      setText(q(this.root, '[data-k="comments"]'), open ? `${open} open ${open === 1 ? 'comment' : 'comments'}` : 'No open comments');
      this.note('review', reviews.length || open ? '' : 'No reviews yet. Ask for one with Request review.');
    }
  }
}
