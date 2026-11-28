import './review.css';
import { api } from '../../api/client';
import { ROUTES, type Render, type Review, type Take } from '../../api/types';
import { el, patchList, q, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { View, ViewCommand, ViewContext } from '../../ui/frame/api';
import { ago, debounce, download, emptyHtml, focus, initials, isStatus, nameOf, postDetail, sentence, users } from '../posts/shared';
import { reviewActions } from './actions';
import { ReviewPage } from './page';

let ctx: ViewContext | null = null;
let queue: Queue | null = null;
let page: ReviewPage | null = null;
let visible = false;

const exportUrl = (ids: string[]): string => `${ROUTES.review}/export.md${ids.length ? `?${ids.map((id) => `post_id=${encodeURIComponent(id)}`).join('&')}` : ''}`;

class Queue {
  readonly root: HTMLElement;
  private all = false;
  private seq = 0;
  private items: Review[] = [];

  constructor(private readonly c: ViewContext) {
    this.root = el(`<div class="fs-page fs-review-queue">
  <div class="fs-page-head">
    <div><h1 class="fs-page-title">Review</h1><p class="fs-page-sub" data-k="sub">&nbsp;</p></div>
    <div class="fs-page-actions"><button class="fs-btn" type="button" data-act="export">${icon('download', 14)}Export review file</button></div>
  </div>
  <div class="fs-review-bar"><div class="fs-seg is-quiet fs-review-seg" role="group" aria-label="Which reviews"><button type="button" aria-pressed="true" data-all="0">Waiting for me</button><button type="button" aria-pressed="false" data-all="1">Everything open</button></div></div>
  <p class="fs-note is-error fs-review-error" role="alert" hidden></p>
  <div class="fs-list fs-review-list">${[1, 2, 3].map((i) => `<div class="fs-row is-skeleton" data-key="__s${i}"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title">Post</span><span class="fs-row-sub">Asked</span></span><span></span></div>`).join('')}</div>
  ${emptyHtml('review', 'Nothing waits for you', 'When someone asks you to review a post, it shows here.')}
</div>`);
    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const seg = t.closest<HTMLButtonElement>('[data-all]');
      if (seg) { this.all = seg.dataset.all === '1'; for (const b of Array.from(this.root.querySelectorAll('[data-all]'))) b.setAttribute('aria-pressed', String(b === seg)); void this.load(); }
      if (t.closest('[data-act="export"]')) download(exportUrl([]));
    });
  }

  async load(): Promise<void> {
    const seq = ++this.seq;
    const err = q(this.root, '.fs-review-error');
    try {
      const [r, people] = await Promise.all([api.get<{ reviews: Review[] }>(`${ROUTES.review}/queue${this.all ? '?all=1' : ''}`), users()]);
      if (seq !== this.seq) return;
      this.items = r.reviews;
      setHidden(err, true);
      patchList(q(this.root, '.fs-review-list'), this.items, {
        key: (x) => x.id,
        create: () => el(`<a class="fs-row fs-review-row"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-mono"></span><span class="fs-badge" data-st="in_review">In review</span></span></a>`),
        update: () => undefined,
      });
      for (const x of this.items) {
        const n = q<HTMLAnchorElement>(this.root, `.fs-review-list [data-key="${CSS.escape(x.id)}"]`);
        n.href = `#/review/${encodeURIComponent(x.post_id)}`;
        const asker = nameOf(people, x.requested_by);
        setText(q(n, '.fs-row-avatar'), initials(asker));
        const forWho = this.all ? ` for ${x.reviewer_id === this.c.user.user_id ? 'you' : nameOf(people, x.reviewer_id)}` : '';
        setText(q(n, '.fs-row-sub'), `Asked by ${x.requested_by === this.c.user.user_id ? 'you' : asker}${forWho}${x.note ? ` · ${x.note}` : ''}`);
        setText(q(n, '.fs-row-meta .fs-mono'), ago(x.created_at));
        setTitle(q(n, '.fs-row-meta .fs-mono'), new Date(x.created_at).toLocaleString());
        const title = q(n, '.fs-row-title');
        if (!title.textContent) setText(title, 'Loading the post');
        void postDetail(x.post_id).then((p) => setText(title, p ? p.title || 'Untitled post' : 'This post was deleted')).catch(() => setText(title, 'The post could not load'));
      }
      const n = this.items.length;
      setText(q(this.root, '[data-k="sub"]'), n ? `${n} open ${n === 1 ? 'review' : 'reviews'}${this.all ? '' : ' waiting for you'}, oldest first` : this.all ? 'No review is open.' : 'No review waits for you.');
      setText(q(this.root, '.fs-empty-title'), this.all ? 'No open reviews' : 'Nothing waits for you');
      setHidden(q(this.root, ':scope > .fs-empty'), n > 0);
    } catch (e) {
      if (seq !== this.seq) return;
      patchList(q(this.root, '.fs-review-list'), [] as Review[], { key: (x) => x.id, create: () => el('<div></div>'), update: () => undefined });
      setText(err, isStatus(e, 404) ? 'Reviews are not available on this server yet.' : `The review queue could not load. ${sentence(e)}`);
      setHidden(err, false);
      setHidden(q(this.root, ':scope > .fs-empty'), true);
    }
  }
}

const onPage = (): boolean => visible && focus.view === 'review' && !!page && !page.root.hidden;
const target = (): string => focus.postId;

const commands: ViewCommand[] = [
  { id: 'post-request-review', label: 'Request Review', icon: 'review', keys: ['Shift+Mod+R'], global: true, enabled: () => reviewActions.canRequest(), run: () => { if (ctx && target()) reviewActions.request(ctx, target()); } },
  { id: 'review-approve', label: 'Approve', icon: 'approve', keys: ['Shift+Mod+A'], global: true, enabled: () => !!ctx && !!target() && !!reviewActions.toAnswer(ctx, target()), run: () => { if (ctx) void reviewActions.decide(ctx, target(), 'approved'); } },
  { id: 'review-request-changes', label: 'Request Changes', icon: 'requestChanges', global: true, enabled: () => !!ctx && !!target() && !!reviewActions.toAnswer(ctx, target()), run: () => { if (ctx) void reviewActions.decide(ctx, target(), 'changes_requested'); } },
  { id: 'review-withdraw', label: 'Withdraw Review', global: true, enabled: () => !!ctx && !!target() && !!reviewActions.toWithdraw(ctx, target()), run: () => { if (ctx) void reviewActions.decide(ctx, target(), 'withdrawn'); } },
  { id: 'comment-add', label: 'Add Comment', icon: 'comment', keys: ['Alt+Mod+M'], global: true, enabled: () => !!target(), run: () => {
    if (onPage()) { page?.comments.focusComposer(); return; }
    const id = target();
    ctx?.go('review', id);
    window.setTimeout(() => page?.comments.focusComposer(), 50);
  } },
  { id: 'comment-next', label: 'Next Comment', icon: 'comment', enabled: () => onPage(), run: () => page?.comments.next() },
  { id: 'comment-resolve', label: 'Resolve Comment', icon: 'check', enabled: () => onPage() && (page?.comments.openCount() ?? 0) > 0, run: () => page?.comments.resolveFocused() },
  { id: 'review-export', label: 'Export Review File', icon: 'download', global: true, description: 'Downloads the voice-over review file for the open post, or for every post from the review queue.', run: () => download(exportUrl(target() ? [target()] : [])) },
];

async function countMine(): Promise<number> {
  const r = await api.get<{ reviews: Review[] }>(`${ROUTES.review}/queue`);
  return r.reviews.length;
}

export const view: View = {
  id: 'review',
  title: 'Review',
  icon: 'review',
  nav: { count: countMine },
  commands,
  setup(c) { ctx = c; },
  mount(root, c) {
    ctx = c;
    const host = el('<div class="fs-review"></div>');
    root.append(host);
    queue = new Queue(c);
    page = new ReviewPage(c, (id) => download(exportUrl([id])));
    host.append(queue.root, page.root);
    const reloadQueue = debounce(() => { if (visible && queue && !queue.root.hidden) void queue.load(); }, 300);
    c.on<{ kind?: string; post_id?: string }>('review', (d) => {
      reloadQueue();
      if (!d?.post_id) return;
      void reviewActions.load(d.post_id).then(() => { c.refreshChrome(); if (page && page.postId === d.post_id) page.paintActions(); });
      if (!page || page.postId !== d.post_id || page.root.hidden) return;
      if (d.kind === 'comment') void page.comments.load(); else void page.loadReviews();
    });
    c.on<{ id?: string; post_id?: string }>('post', (d) => {
      const id = d?.id ?? d?.post_id;
      if (id && page && page.postId === id && !page.root.hidden) void page.load();
      reloadQueue();
    });
    c.on<Take>('take', (t) => { if (t?.post_id && page && !page.root.hidden) page.onTake(t); });
    c.on<Render>('render', (r) => { if (r?.post_id && page && !page.root.hidden) page.onRender(r); });
  },
  show(rest) {
    visible = true;
    const id = decodeURIComponent(rest.split('/')[0] ?? '');
    if (!queue || !page || !ctx) return;
    if (id) {
      setHidden(queue.root, true);
      focus.view = 'review'; focus.postId = id; focus.status = '';
      page.show(id);
      ctx.setTitle('Review');
    } else {
      page.hide();
      setHidden(queue.root, false);
      focus.view = ''; focus.postId = ''; focus.status = '';
      void queue.load();
      ctx.setTitle('Review');
    }
    ctx.refreshChrome();
  },
  hide() {
    visible = false;
    page?.stop();
    if (focus.view === 'review') { focus.view = ''; focus.postId = ''; focus.status = ''; }
  },
  reload() {
    if (queue && !queue.root.hidden) void queue.load();
    if (page && !page.root.hidden) void page.load();
  },
};
