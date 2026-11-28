import { ApiError } from '../../api/client';
import { el, patchList, q, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { copyText, download, fileUrl, sentence } from '../posts/shared';
import { act, load, nameOfPlatform, type Publication } from './data';
import type { Store } from './state';

export function steps(text: string): string[] {
  const lines = text.split(/\n+/).map((t) => t.trim()).filter(Boolean);
  let parts = lines.length > 1 ? lines : text.split(/\s+(?=\d+[.)]\s)/).map((t) => t.trim()).filter(Boolean);
  if (parts.length === 1) parts = (parts[0] ?? '').split(/(?<=[.!?])\s+(?=[A-Z])/);
  return parts.map((t) => t.replace(/^\d+[.)]\s*/, ''));
}

export class HandoffSection {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private dismissed = new Set<string>();
  private done = new Set<string>();
  private msgs = new Map<string, { text: string; error: boolean }>();
  titles: (postId: string) => string = () => '';
  onPosted: (p: Publication) => void = () => undefined;

  constructor(private readonly s: Store) {
    this.root = el(`<section class="fs-section fs-pub-hands" aria-label="Post by hand" hidden>
  <div class="fs-section-head"><h2 class="fs-section-title">Post these by hand</h2><span class="fs-badge is-count" data-k="n">0</span></div>
  <div class="fs-pub-hand-list"></div>
</section>`);
    this.list = q(this.root, '.fs-pub-hand-list');
    this.root.addEventListener('click', (e) => this.click(e));
    s.on('pubs', () => this.paint());
  }

  markDone(variantId: string): void { this.done.add(variantId); this.paint(); }

  open(): Publication[] {
    const newest = new Map<string, Publication>();
    for (const p of this.s.pubs.values()) {
      const had = newest.get(p.variant_id);
      if (!had || p.created_at > had.created_at) newest.set(p.variant_id, p);
    }
    return [...newest.values()].filter((p) => p.state === 'handoff' && !!p.handoff && !p.dry_run && !this.dismissed.has(p.id) && !this.done.has(p.variant_id)).sort((a, b) => b.created_at - a.created_at);
  }

  paint(): void {
    const items = this.open();
    patchList(this.list, items, {
      key: (p) => p.id,
      create: (p) => { const n = this.panel(); this.paintPanel(n, p); return n; },
      update: (n, p) => this.paintPanel(n, p),
    });
    setText(q(this.root, '[data-k="n"]'), String(items.length));
    setHidden(this.root, !items.length);
  }

  private panel(): HTMLElement {
    return el(`<section class="fs-panel fs-pub-hand">
  <div class="fs-panel-head"><span class="fs-panel-title" data-k="title"></span><span class="fs-note" data-k="sub"></span>
    <div class="fs-panel-tools"><button class="fs-icon-btn is-sm" type="button" data-act="dismiss" aria-label="Hide this hand-off" title="Hide">${icon('close', 14)}</button></div></div>
  <div class="fs-group-body">
    <ol class="fs-pub-steps" data-k="steps"></ol>
    <textarea class="fs-input fs-pub-copy" rows="3" readonly data-k="copy" aria-label="Text to paste"></textarea>
    <div class="fs-pub-hand-tools">
      <button class="fs-btn fs-btn-sm" type="button" data-act="open">${icon('external', 14)}Open</button>
      <button class="fs-btn fs-btn-sm" type="button" data-act="copy">${icon('copy', 14)}Copy text</button>
      <button class="fs-btn fs-btn-sm" type="button" data-act="clip">${icon('download', 14)}Download the clip</button>
      <button class="fs-btn fs-btn-sm fs-btn-primary" type="button" data-act="posted">${icon('check', 14)}I posted it</button>
    </div>
    <p class="fs-note" role="status" aria-live="polite" data-k="msg" hidden></p>
  </div>
</section>`);
  }

  private paintPanel(n: HTMLElement, p: Publication): void {
    n.dataset.pub = p.id;
    const h = p.handoff;
    const name = nameOfPlatform(p.platform);
    const acct = this.s.account(p.account_id);
    setText(q(n, '[data-k="title"]'), `Post by hand on ${name}`);
    setText(q(n, '[data-k="sub"]'), [acct?.handle ? `as ${acct.handle}` : '', this.titles(p.post_id)].filter(Boolean).join(' · '));
    const list = steps(h?.steps ?? '');
    patchList(q(n, '[data-k="steps"]'), list.map((t, i) => ({ t, k: String(i) })), {
      key: (x) => x.k,
      create: (x) => { const li = el('<li></li>'); setText(li, x.t); return li; },
      update: (li, x) => setText(li, x.t),
    });
    const copy = q<HTMLTextAreaElement>(n, '[data-k="copy"]');
    if (copy.value !== (h?.copy_text ?? '')) copy.value = h?.copy_text ?? '';
    setHidden(q(n, '[data-act="open"]'), !h?.open_url);
    q(n, '[data-act="open"]').setAttribute('aria-label', `Open ${name} in a new tab`);
    setHidden(q(n, '[data-act="clip"]'), !h?.asset_id);
    const m = this.msgs.get(p.id);
    const msg = q(n, '[data-k="msg"]');
    setText(msg, m?.text ?? '');
    msg.classList.toggle('is-error', !!m?.error);
    setHidden(msg, !m?.text);
  }

  private say(id: string, text: string, error = false): void { this.msgs.set(id, { text, error }); this.paint(); }

  private click(e: MouseEvent): void {
    const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-act]');
    const id = b?.closest<HTMLElement>('[data-pub]')?.dataset.pub ?? '';
    const p = this.s.pubs.get(id);
    if (!b || !p?.handoff) return;
    const h = p.handoff;
    const a = b.dataset.act;
    if (a === 'dismiss') { this.dismissed.add(id); this.paint(); }
    else if (a === 'open') { const w = window.open(h.open_url, '_blank', 'noopener'); if (!w) this.say(id, 'The browser blocked the new tab. Allow pop-ups for FormSocial and press Open again.', true); }
    else if (a === 'copy') void copyText(h.copy_text).then((ok) => this.say(id, ok ? 'The text is copied.' : 'The browser did not allow copying. Select the text above and copy it.', !ok));
    else if (a === 'clip') download(fileUrl(h.asset_id));
    else if (a === 'posted') void this.posted(p, b);
  }

  private async posted(p: Publication, b: HTMLButtonElement): Promise<void> {
    const name = nameOfPlatform(p.platform);
    const url = await this.s.ctx.prompt(`Where is the post on ${name}?`, '', { label: 'Address of the post', okLabel: 'Save', placeholder: 'https://', note: `Open the post on ${name}, copy its address from the browser and paste it here. FormSocial marks this text as published.` });
    if (url === null) return;
    if (!/^https?:\/\/\S+$/i.test(url)) { this.say(p.id, 'That is not a web address. Paste the address that starts with https://, then press I posted it again.', true); return; }
    b.disabled = true;
    try {
      for (let i = 0; i < 2; i++) {
        const post = await load.post(p.post_id);
        const v = post.variants?.find((x) => x.id === p.variant_id);
        if (!v) { this.say(p.id, 'This text no longer exists on the post, so nothing was saved.', true); return; }
        try {
          await act.variant(p.post_id, v, { status: 'published', remote_url: url, published_at: Date.now() });
          this.done.add(p.variant_id);
          this.s.ctx.toast(`The ${name} text is marked as published.`);
          this.onPosted(p);
          this.paint();
          return;
        } catch (e) { if (!(e instanceof ApiError && e.code === 'stale') || i === 1) throw e; }
      }
    } catch (e) {
      this.say(p.id, `It was not saved. ${sentence(e)}`, true);
    } finally { b.disabled = false; }
  }
}
