import { api } from '../../api/client';
import { ROUTES, type Review } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, setClass, setHidden, setText } from '../../ui/kit/dom';
import type { ViewContext } from '../../ui/frame/api';
import { fillOptions } from '../posts/library';
import { focus, sentence, users } from '../posts/shared';

class RequestDialog extends Dialog {
  private readonly who = el<HTMLSelectElement>('<select aria-label="Reviewer"></select>');
  private readonly note = el<HTMLTextAreaElement>('<textarea class="fs-input" rows="3" placeholder="What should they look at? (optional)"></textarea>');
  private readonly msg = el('<p class="fs-note" role="status" hidden></p>');
  private readonly ok: HTMLButtonElement;
  private postId = '';
  private done: (() => void) | null = null;

  constructor(private readonly ctx: ViewContext) {
    super('Request review', 460);
    this.field('Reviewer', this.who);
    const n = this.field('Note', this.note);
    n.classList.add('is-top');
    this.body.append(this.msg);
    enhanceSelect(this.who);
    this.button('Cancel', 'ghost', () => this.close());
    this.ok = this.button('Send for review', 'primary', () => void this.send());
  }

  async ask(postId: string, onDone: () => void): Promise<void> {
    this.postId = postId;
    this.done = onDone;
    this.note.value = '';
    setHidden(this.msg, true);
    const people = [...(await users(true)).values()].filter((u) => u.id !== this.ctx.user.user_id);
    fillOptions(this.who, null, people.map((u) => ({ v: u.id, t: `${u.display || u.name}${u.role === 'owner' ? ' (owner)' : ''}` })));
    this.ok.disabled = !people.length;
    if (!people.length) this.say('There is nobody else to ask yet. The owner can add a second person in Settings, under People.', true);
    this.open(people.length ? this.note : null);
  }

  private say(text: string, error: boolean): void { setText(this.msg, text); setClass(this.msg, 'is-error', error); setHidden(this.msg, !text); }

  private async send(): Promise<void> {
    if (!this.who.value) { this.say('Pick who should review the post.', true); return; }
    setClass(this.ok, 'is-busy', true);
    try {
      await api.post(`${ROUTES.review}/posts/${encodeURIComponent(this.postId)}/request`, { reviewer_id: this.who.value, note: this.note.value.trim() });
      const name = this.who.selectedOptions[0]?.textContent ?? 'the reviewer';
      this.close();
      this.ctx.toast(`Review requested from ${name}.`);
      this.done?.();
    } catch (e) { this.say(`The review was not requested. ${sentence(e)}`, true); }
    finally { setClass(this.ok, 'is-busy', false); }
  }
}

class ReviewActions {
  private readonly cache = new Map<string, Review[]>();
  private dlg: RequestDialog | null = null;

  async load(postId: string): Promise<Review[]> {
    try {
      const r = await api.get<{ reviews: Review[] }>(`${ROUTES.review}/posts/${encodeURIComponent(postId)}`);
      this.cache.set(postId, r.reviews);
      return r.reviews;
    } catch { return this.cache.get(postId) ?? []; }
  }

  reviews(postId: string): Review[] { return this.cache.get(postId) ?? []; }

  toAnswer(ctx: ViewContext, postId: string): Review | null {
    const open = this.reviews(postId).filter((r) => r.state === 'open');
    return open.find((r) => r.reviewer_id === ctx.user.user_id) ?? (ctx.user.role === 'owner' ? open[0] ?? null : null);
  }

  toWithdraw(ctx: ViewContext, postId: string): Review | null {
    const open = this.reviews(postId).filter((r) => r.state === 'open');
    return open.find((r) => r.requested_by === ctx.user.user_id) ?? (ctx.user.role === 'owner' ? open[0] ?? null : null);
  }

  canRequest(): boolean { return !!focus.postId && (focus.status === 'draft' || focus.status === 'in_review'); }

  request(ctx: ViewContext, postId: string): void {
    this.dlg ??= new RequestDialog(ctx);
    void this.dlg.ask(postId, () => { void this.load(postId).then(() => ctx.refreshChrome()); });
  }

  async decide(ctx: ViewContext, postId: string, state: 'approved' | 'changes_requested' | 'withdrawn'): Promise<void> {
    const r = state === 'withdrawn' ? this.toWithdraw(ctx, postId) : this.toAnswer(ctx, postId);
    if (!r) { ctx.toast('There is no open review here that you can answer.', 'error'); return; }
    let note = '';
    if (state === 'changes_requested') {
      const n = await ctx.prompt('Request changes', '', { label: 'What should change?', okLabel: 'Request changes', placeholder: 'Say what to fix', note: 'The post goes back to draft so its writer can change it.' });
      if (n === null) return;
      note = n;
    } else if (state === 'withdrawn') {
      if (!(await ctx.confirm('Withdraw this review?', 'The reviewer no longer needs to look at it. If no other review is open, the post goes back to draft.', 'Withdraw'))) return;
    }
    try {
      await api.post(`${ROUTES.review}/${encodeURIComponent(r.id)}/decide`, { state, note });
      ctx.toast(state === 'approved' ? 'You approved the post.' : state === 'changes_requested' ? 'Changes requested. The post is back in draft.' : 'The review is withdrawn.');
      await this.load(postId);
      ctx.refreshChrome();
    } catch (e) { ctx.toast(`Nothing changed. ${sentence(e)}`, 'error'); }
  }
}

export const reviewActions = new ReviewActions();
