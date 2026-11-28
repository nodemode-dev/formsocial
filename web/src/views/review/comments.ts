import { api } from '../../api/client';
import { ROUTES, type Comment } from '../../api/types';
import { el, patchList, q, setClass, setHidden, setHtml, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { ago, initials, nameOf, sentence, users, type User } from '../posts/shared';

export interface Target { kind: Comment['target_kind']; id: string }
export type Labeler = (t: Target) => string;

export class Comments {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly box: HTMLTextAreaElement;
  private readonly send: HTMLButtonElement;
  private readonly showAll: HTMLInputElement;
  private all: Comment[] = [];
  private people = new Map<string, User>();
  private target: Target = { kind: 'post', id: '' };
  private seq = 0;
  postId = '';
  label: Labeler = () => 'On the post';
  jump: (t: Target) => void = () => undefined;

  constructor(private readonly ctx: ViewContext) {
    this.root = el(`<section class="fs-panel fs-review-comments" aria-label="Comments">
  <div class="fs-panel-head"><span class="fs-panel-title">${icon('comment', 14)}Comments</span><span class="fs-panel-count" data-k="count"></span><div class="fs-panel-tools"><label class="fs-check fs-review-show"><input type="checkbox">Resolved</label></div></div>
  <div class="fs-group-body">
    <div class="fs-review-composer">
      <div class="fs-review-target"><span class="fs-format" data-k="target">On the post</span><button class="fs-link" type="button" data-act="untarget" hidden>On the whole post instead</button></div>
      <textarea class="fs-input" rows="3" aria-label="New comment" placeholder="Write a comment. Ctrl+Enter sends it."></textarea>
      <div class="fs-review-composer-foot"><p class="fs-note is-error" role="alert" hidden></p><button class="fs-btn fs-btn-sm fs-btn-primary" type="button" data-act="send">Comment</button></div>
    </div>
    <p class="fs-note" data-k="state" role="status">Loading comments</p>
    <div class="fs-review-threads"></div>
  </div>
</section>`);
    this.list = q(this.root, '.fs-review-threads');
    this.box = q<HTMLTextAreaElement>(this.root, '.fs-review-composer textarea');
    this.send = q<HTMLButtonElement>(this.root, '[data-act="send"]');
    this.showAll = q<HTMLInputElement>(this.root, '.fs-review-show input');
    this.showAll.addEventListener('change', () => this.paint());
    this.send.addEventListener('click', () => void this.post());
    this.box.addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); void this.post(); } });
    q(this.root, '[data-act="untarget"]').addEventListener('click', () => this.aim({ kind: 'post', id: '' }));
    this.list.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const thread = t.closest<HTMLElement>('.fs-review-thread');
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (!thread?.dataset.key || !act) return;
      const c = this.all.find((x) => x.id === thread.dataset.key);
      if (!c) return;
      if (act === 'reply') { const b = q(thread, '.fs-review-reply-box'); setHidden(b, false); q<HTMLTextAreaElement>(b, 'textarea').focus(); }
      else if (act === 'reply-cancel') setHidden(q(thread, '.fs-review-reply-box'), true);
      else if (act === 'reply-send') void this.reply(thread, c);
      else if (act === 'resolve') void this.resolve(c, !c.resolved);
      else if (act === 'goto') this.jump({ kind: c.target_kind, id: c.target_id });
    });
    this.list.addEventListener('keydown', (e) => {
      const t = e.target as HTMLElement;
      if (t.matches('.fs-review-reply-box textarea') && e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); q<HTMLButtonElement>(t.closest('.fs-review-reply-box') as HTMLElement, '[data-act="reply-send"]').click(); }
      if (t.matches('.fs-review-reply-box textarea') && e.key === 'Escape') { e.stopPropagation(); setHidden(t.closest('.fs-review-reply-box') as HTMLElement, true); q<HTMLButtonElement>(t.closest('.fs-review-thread') as HTMLElement, '[data-act="reply"]').focus(); }
    });
  }

  openCount(): number { return this.all.filter((c) => !c.parent_id && !c.resolved).length; }

  setPost(postId: string): void {
    if (postId !== this.postId) { this.postId = postId; this.all = []; this.aim({ kind: 'post', id: '' }); this.box.value = ''; setText(q(this.root, '[data-k="state"]'), 'Loading comments'); setHidden(q(this.root, '[data-k="state"]'), false); this.paint(); }
    void this.load();
  }

  async load(): Promise<void> {
    const seq = ++this.seq;
    const id = this.postId;
    try {
      const [r, people] = await Promise.all([api.get<{ comments: Comment[] }>(`${ROUTES.review}/posts/${encodeURIComponent(id)}/comments`), users()]);
      if (seq !== this.seq) return;
      this.all = r.comments;
      this.people = people;
      setHidden(q(this.root, '[data-k="state"]'), true);
      this.paint();
    } catch (e) {
      if (seq !== this.seq) return;
      const s = q(this.root, '[data-k="state"]');
      setText(s, `The comments could not load. ${sentence(e)}`);
      setHidden(s, false);
    }
  }

  aim(t: Target): void {
    this.target = t;
    setText(q(this.root, '[data-k="target"]'), t.kind === 'post' ? 'On the post' : this.label(t));
    setHidden(q(this.root, '[data-act="untarget"]'), t.kind === 'post');
  }

  focusComposer(t?: Target): void {
    if (t) this.aim(t);
    this.box.focus();
    this.box.scrollIntoView({ block: 'nearest' });
  }

  next(): void {
    const threads = Array.from(this.list.querySelectorAll<HTMLElement>('.fs-review-thread:not(.is-resolved)'));
    if (!threads.length) { this.ctx.toast('There are no open comments.'); return; }
    const at = threads.findIndex((t) => t.contains(document.activeElement));
    const n = threads[(at + 1) % threads.length] as HTMLElement;
    n.focus();
    n.scrollIntoView({ block: 'nearest' });
  }

  resolveFocused(): void {
    const t = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>('.fs-review-thread') ?? this.list.querySelector<HTMLElement>('.fs-review-thread:not(.is-resolved)');
    const c = this.all.find((x) => x.id === t?.dataset.key);
    if (c) void this.resolve(c, true); else this.ctx.toast('There are no open comments to resolve.');
  }

  repaint(): void { this.paint(); }

  private paint(): void {
    const top = this.all.filter((c) => !c.parent_id && (this.showAll.checked || !c.resolved)).reverse();
    patchList(this.list, top, {
      key: (c) => c.id,
      create: (c) => { const n = this.thread(); this.paintThread(n, c); return n; },
      update: (n, c) => this.paintThread(n, c),
    });
    const open = this.openCount();
    setText(q(this.root, '[data-k="count"]'), open ? `${open} open` : '');
    if (!this.all.length && q(this.root, '[data-k="state"]').hidden) { setText(q(this.root, '[data-k="state"]'), 'No comments yet. The first one starts the conversation.'); setHidden(q(this.root, '[data-k="state"]'), false); }
    else if (this.all.length && !top.length) { setText(q(this.root, '[data-k="state"]'), 'Every comment is resolved. Tick Resolved to see them.'); setHidden(q(this.root, '[data-k="state"]'), false); }
    else if (top.length) setHidden(q(this.root, '[data-k="state"]'), true);
  }

  private thread(): HTMLElement {
    const n = el(`<article class="fs-review-thread" tabindex="-1">
  <div class="fs-review-replies"></div>
  <div class="fs-review-thread-tools"><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="reply">${icon('comment', 14)}Reply</button><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="resolve"></button></div>
  <div class="fs-review-reply-box" hidden><textarea class="fs-input" rows="2" aria-label="Reply"></textarea><div class="fs-review-composer-foot"><p class="fs-note is-error" role="alert" hidden></p><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="reply-cancel">Cancel</button><button class="fs-btn fs-btn-sm fs-btn-primary" type="button" data-act="reply-send">Reply</button></div></div>
</article>`);
    const head = this.bubble();
    head.dataset.k = 'head';
    n.prepend(head);
    return n;
  }

  private bubble(): HTMLElement {
    return el(`<div class="fs-review-c"><span class="fs-row-avatar"></span><div class="fs-review-c-main"><div class="fs-review-c-line"><span class="fs-review-c-who"></span><span class="fs-review-c-when"></span></div><button class="fs-format fs-review-c-target" type="button" data-act="goto" hidden></button><p class="fs-review-c-body"></p></div></div>`);
  }

  private paintBubble(n: HTMLElement, c: Comment): void {
    const who = nameOf(this.people, c.author_id);
    setText(q(n, '.fs-row-avatar'), initials(who));
    setText(q(n, '.fs-review-c-who'), who);
    setText(q(n, '.fs-review-c-when'), ago(c.created_at));
    setTitle(q(n, '.fs-review-c-when'), new Date(c.created_at).toLocaleString());
    setText(q(n, '.fs-review-c-body'), c.body);
    const tgt = q<HTMLButtonElement>(n, '.fs-review-c-target');
    const onPost = c.target_kind === 'post' || !!c.parent_id;
    setHidden(tgt, onPost);
    if (!onPost) setText(tgt, this.label({ kind: c.target_kind, id: c.target_id }));
  }

  private paintThread(n: HTMLElement, c: Comment): void {
    this.paintBubble(q(n, '[data-k="head"]'), c);
    setClass(n, 'is-resolved', c.resolved);
    const r = q(n, '[data-act="resolve"]');
    setHtml(r, `${icon(c.resolved ? 'undo' : 'check', 14)}${c.resolved ? 'Reopen' : 'Resolve'}`, c.resolved ? 'reopen' : 'resolve');
    const replies = this.all.filter((x) => x.parent_id === c.id);
    patchList(q(n, '.fs-review-replies'), replies, {
      key: (x) => x.id,
      create: (x) => { const b = this.bubble(); this.paintBubble(b, x); return b; },
      update: (b, x) => this.paintBubble(b, x),
    });
  }

  private async post(): Promise<void> {
    const body = this.box.value.trim();
    const err = q(this.root, '.fs-review-composer .fs-note');
    if (!body) { setText(err, 'Write something first.'); setHidden(err, false); this.box.focus(); return; }
    setClass(this.send, 'is-busy', true);
    try {
      const out = await api.post<{ comment: Comment }>(`${ROUTES.review}/posts/${encodeURIComponent(this.postId)}/comments`, { body, target_kind: this.target.kind, target_id: this.target.id });
      this.box.value = '';
      setHidden(err, true);
      if (!this.all.some((c) => c.id === out.comment.id)) this.all.push(out.comment);
      this.aim({ kind: 'post', id: '' });
      this.paint();
    } catch (e) { setText(err, `The comment was not sent. ${sentence(e)}`); setHidden(err, false); }
    finally { setClass(this.send, 'is-busy', false); }
  }

  private async reply(thread: HTMLElement, parent: Comment): Promise<void> {
    const box = q(thread, '.fs-review-reply-box');
    const ta = q<HTMLTextAreaElement>(box, 'textarea');
    const err = q(box, '.fs-note');
    const body = ta.value.trim();
    if (!body) { setText(err, 'Write the reply first.'); setHidden(err, false); ta.focus(); return; }
    try {
      const out = await api.post<{ comment: Comment }>(`${ROUTES.review}/posts/${encodeURIComponent(this.postId)}/comments`, { body, parent_id: parent.id, target_kind: parent.target_kind, target_id: parent.target_id });
      ta.value = '';
      setHidden(err, true);
      setHidden(box, true);
      if (!this.all.some((c) => c.id === out.comment.id)) this.all.push(out.comment);
      this.paint();
      q<HTMLButtonElement>(thread, '[data-act="reply"]').focus();
    } catch (e) { setText(err, `The reply was not sent. ${sentence(e)}`); setHidden(err, false); }
  }

  private async resolve(c: Comment, resolved: boolean): Promise<void> {
    try {
      await api.post(`${ROUTES.review}/comments/${encodeURIComponent(c.id)}/resolve`, { resolved });
      c.resolved = resolved;
      const keep = this.list.querySelector<HTMLElement>(`[data-key="${CSS.escape(c.id)}"]`)?.nextElementSibling as HTMLElement | null;
      this.paint();
      if (resolved && !this.showAll.checked) keep?.focus();
      this.ctx.toast(resolved ? 'Comment resolved.' : 'Comment reopened.', 'info', resolved ? { label: 'Undo', run: () => void this.resolve(c, false) } : undefined);
    } catch (e) { this.ctx.toast(`Nothing changed. ${sentence(e)}`, 'error'); }
  }
}
