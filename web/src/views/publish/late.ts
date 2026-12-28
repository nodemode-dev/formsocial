import { api } from '../../api/client';
import { ROUTES, type Post, type Topic } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { anyDialogOpen, Dialog } from '../../ui/kit/dialogs';
import { el, patchList, q, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { allPosts, debounce, fromLocalInput, sentence, toLocalInput, when } from '../posts/shared';
import { publishAll } from './actions';
import { load } from './data';
import type { Store } from './state';

const LATE_AFTER = 24 * 60 * 60 * 1000;
const EVERY = 5 * 60 * 1000;

class LatePosts {
  private readonly button = el<HTMLButtonElement>(`<button class="fs-st fs-st-late" type="button" hidden>${icon('warn', 12)}<span></span></button>`);
  private readonly dialog = new Dialog('Posts that did not go out', 560);
  private readonly list = el('<div class="fs-late-list"></div>');
  private readonly none = el('<p class="fs-note" hidden>Nothing is waiting here any more.</p>');
  private readonly sent = new Set<string>();
  private posts: Post[] = [];
  private told = false;
  private readonly soon = debounce(() => void this.refresh(), 500);

  constructor(private readonly s: Store) {
    const note = el('<p class="fs-note"></p>');
    setText(note, 'Their time passed and they were not published. Nothing goes out until you choose: publish now, or set a new time.');
    this.dialog.body.append(note, this.list, this.none);
    this.dialog.button('Close', 'ghost', () => this.dialog.close());
    document.querySelector('.fs-status-right')?.prepend(this.button);
    this.button.addEventListener('click', () => this.dialog.open(this.dialog.frame));
    this.list.addEventListener('click', (e) => this.click(e));
  }

  watch(c: ViewContext): void {
    c.on('post', () => this.soon());
    c.on('publication' as Topic, () => this.soon());
    window.setInterval(() => void this.refresh(), EVERY);
    void this.refresh();
  }

  private async refresh(): Promise<void> {
    await this.markSent();
    let all: Post[];
    try { all = await allPosts('&status=scheduled&with=variants'); } catch { return; }
    const limit = Date.now() - LATE_AFTER;
    this.posts = all
      .filter((p) => p.publish_at > 0 && p.publish_at < limit && !(p.variants ?? []).some((v) => v.status === 'published'))
      .sort((a, b) => a.publish_at - b.publish_at);
    this.paint();
    if (!this.posts.length || this.told) return;
    if (anyDialogOpen()) { window.setTimeout(() => this.soon(), 3000); return; }
    this.told = true;
    this.dialog.open(this.dialog.frame);
  }

  private async markSent(): Promise<void> {
    for (const id of [...this.sent]) {
      try {
        const pubs = await load.publications(id);
        if (pubs.some((p) => p.state === 'queued' || p.state === 'running')) continue;
        if (!pubs.some((p) => p.state === 'published' && !p.dry_run)) continue;
        this.sent.delete(id);
        const post = await load.post(id);
        if (post.status === 'scheduled') await api.post(`${ROUTES.posts}/${encodeURIComponent(id)}/status`, { status: 'published', rev: post.rev });
      } catch { continue; }
    }
  }

  private paint(): void {
    const n = this.posts.length;
    setHidden(this.button, n === 0);
    setHidden(this.none, n > 0);
    const text = `${n} ${n === 1 ? 'post' : 'posts'} did not go out`;
    setText(q(this.button, 'span'), text);
    setTitle(this.button, `${text}. Publish now or set a new time.`);
    patchList(this.list, this.posts, {
      key: (p) => p.id,
      create: (p) => {
        const row = el(`<div class="fs-late-row">
  <div class="fs-late-head"><a class="fs-link" data-k="title"></a><span class="fs-note" data-k="due"></span></div>
  <div class="fs-late-tools">
    <input class="fs-input is-mono" type="datetime-local" aria-label="New publish time">
    <button class="fs-btn fs-btn-sm" type="button" data-act="move">Reschedule</button>
    <button class="fs-btn fs-btn-sm fs-btn-primary" type="button" data-act="now">Publish now</button>
  </div>
  <p class="fs-note is-error" role="alert" data-k="msg" hidden></p>
</div>`);
        q<HTMLInputElement>(row, 'input').min = toLocalInput(Date.now());
        this.paintRow(row, p);
        return row;
      },
      update: (row, p) => this.paintRow(row, p),
    });
  }

  private paintRow(row: HTMLElement, p: Post): void {
    const title = q<HTMLAnchorElement>(row, '[data-k="title"]');
    const href = `#/posts/${encodeURIComponent(p.id)}`;
    if (title.getAttribute('href') !== href) title.setAttribute('href', href);
    setText(title, p.title || 'Untitled post');
    setText(q(row, '[data-k="due"]'), `Was due ${when(p.publish_at)}`);
  }

  private say(row: HTMLElement, text: string): void {
    const m = q(row, '[data-k="msg"]');
    setText(m, text);
    setHidden(m, !text);
  }

  private click(e: Event): void {
    const t = e.target as HTMLElement;
    if (t.closest('a')) { this.dialog.close(); return; }
    const b = t.closest<HTMLButtonElement>('button[data-act]');
    const row = t.closest<HTMLElement>('.fs-late-row');
    const post = this.posts.find((p) => p.id === row?.dataset.key);
    if (!b || !row || !post || b.disabled) return;
    this.say(row, '');
    this.dialog.frame.focus();
    b.disabled = true;
    void (b.dataset.act === 'now' ? this.publish(post) : this.move(post, row)).finally(() => { b.disabled = false; });
  }

  private async publish(post: Post): Promise<void> {
    await this.s.loadSettings();
    let unsure: string | undefined;
    try {
      unsure = (await load.publications(post.id)).find((p) => !p.dry_run && /in case it went out|may have gone out/.test(p.error))?.error;
    } catch (e) { this.s.ctx.toast(`The post could not be read. ${sentence(e)}`, 'error'); return; }
    if (unsure && !(await this.s.ctx.confirm('Did you check the platform?', `${unsure} Publishing again can post it a second time.`, 'I checked, go on', true))) return;
    if (!(await publishAll(this.s, post.id))) return;
    if (!this.s.dryRun) this.sent.add(post.id);
    this.soon();
  }

  private async move(post: Post, row: HTMLElement): Promise<void> {
    const input = q<HTMLInputElement>(row, 'input');
    const at = fromLocalInput(input.value);
    if (!at || at <= Date.now()) { this.say(row, 'Pick a time in the future first.'); input.focus(); return; }
    try {
      await api.patch(`${ROUTES.posts}/${encodeURIComponent(post.id)}`, { rev: post.rev, publish_at: at });
      this.s.ctx.toast(`The post now goes out ${when(at)}.`);
    } catch (e) {
      this.say(row, `The time was not saved. ${sentence(e)}`);
    }
    await this.refresh();
  }
}

export function watchLate(c: ViewContext, s: Store): void {
  new LatePosts(s).watch(c);
}
