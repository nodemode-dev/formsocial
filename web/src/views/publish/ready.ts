import { ApiError } from '../../api/client';
import type { Post, Variant } from '../../api/types';
import { el, patchList, q, setClass, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { PLATFORM_ICON, STATUS_LABEL, emptyHtml, sentence, when } from '../posts/shared';
import { publishAll, publishOne } from './actions';
import { act, handleOf, load, nameOfPlatform, type Plan, type PlanItem } from './data';
import type { Store } from './state';

interface Entry { post: Post; plan: Plan | null; error: string; busy: Set<string>; msgs: Map<string, { text: string; error: boolean }> }

const VAR_LABEL: Record<Variant['status'], string> = { draft: 'Draft', ready: 'Ready', published: 'Published', failed: 'Failed' };

export class ReadySection {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly err: HTMLElement;
  private entries = new Map<string, Entry>();
  private order: string[] = [];
  private loaded = false;
  private timers = new Map<string, number>();
  focusId = '';

  constructor(private readonly s: Store) {
    this.root = el(`<section class="fs-section fs-pub-ready" aria-label="Ready to publish">
  <div class="fs-section-head"><h2 class="fs-section-title">Ready to publish</h2><span class="fs-note" data-k="sub">&nbsp;</span></div>
  <p class="fs-note is-error" role="alert" data-k="err" hidden></p>
  <div class="fs-pub-posts">${[1, 2].map((i) => `<section class="fs-panel fs-pub-post is-skeleton" data-key="__s${i}"><div class="fs-panel-head"><span class="fs-panel-title">&nbsp;</span></div><div class="fs-group-body"><div class="fs-pub-item"></div></div></section>`).join('')}</div>
  ${emptyHtml('publish', 'Nothing is waiting to go out', 'Approve a post, or schedule one, and it shows here with what each platform would get.')}
</section>`);
    this.list = q(this.root, '.fs-pub-posts');
    this.err = q(this.root, '[data-k="err"]');
    this.root.addEventListener('click', (e) => this.click(e));
    this.root.addEventListener('change', (e) => this.change(e));
  }

  posts(): Post[] { return this.order.map((id) => this.entries.get(id)?.post).filter((p): p is Post => !!p); }
  entry(id: string): Entry | undefined { return this.entries.get(id); }

  async reload(): Promise<void> {
    try {
      const posts = await load.queue();
      setHidden(this.err, true);
      const seen = new Set(posts.map((p) => p.id));
      for (const id of [...this.entries.keys()]) if (!seen.has(id)) this.entries.delete(id);
      for (const p of posts) {
        const e = this.entries.get(p.id);
        if (e) e.post = p; else this.entries.set(p.id, { post: p, plan: null, error: '', busy: new Set(), msgs: new Map() });
      }
      this.order = posts.sort((a, b) => (a.publish_at || Infinity) - (b.publish_at || Infinity) || b.updated_at - a.updated_at).map((p) => p.id);
      const first = !this.loaded;
      if (first) await Promise.all(posts.map((p) => this.loadPlan(p.id)));
      this.loaded = true;
      this.paint();
      if (!first) await Promise.all(posts.map((p) => this.loadPlan(p.id)));
    } catch (e) {
      setText(this.err, `The posts waiting to go out did not load. ${sentence(e)}`);
      setHidden(this.err, false);
      this.loaded = true;
      this.paint();
    }
  }

  async loadPlan(id: string): Promise<void> {
    const e = this.entries.get(id);
    if (!e) return;
    try { e.plan = await load.plan(id); e.error = ''; } catch (x) { e.error = `What would be sent could not be worked out. ${sentence(x)}`; }
    this.s.dryRun = e.plan?.dry_run ?? this.s.dryRun;
    this.paint();
  }

  later(id: string, fresh?: Post): void {
    if (fresh) {
      const live = fresh.status === 'approved' || fresh.status === 'scheduled';
      const e = this.entries.get(fresh.id);
      if (!live) { if (e) { this.entries.delete(fresh.id); this.order = this.order.filter((x) => x !== fresh.id); this.paint(); } return; }
      if (e) e.post = { ...e.post, ...fresh };
      else { void this.reload(); return; }
    }
    if (!this.entries.has(id)) return;
    window.clearTimeout(this.timers.get(id));
    this.timers.set(id, window.setTimeout(() => void this.loadPlan(id), 400));
  }

  paint(): void {
    const posts = this.posts();
    patchList(this.list, this.loaded ? posts : [], {
      key: (p) => p.id,
      create: (p) => { const n = this.card(); this.paintCard(n, p.id); return n; },
      update: (n, p) => this.paintCard(n, p.id),
    });
    if (!this.loaded) return;
    setHidden(q(this.root, ':scope > .fs-empty'), posts.length > 0 || !this.err.hidden);
    const texts = posts.reduce((n, p) => n + (p.variants ?? []).filter((v) => v.status === 'ready').length, 0);
    setText(q(this.root, '[data-k="sub"]'), posts.length ? `${posts.length} ${posts.length === 1 ? 'post' : 'posts'}, ${texts} ${texts === 1 ? 'text' : 'texts'} marked ready` : ' ');
    if (this.focusId) {
      const n = this.list.querySelector<HTMLElement>(`[data-key="${CSS.escape(this.focusId)}"]`);
      for (const c of Array.from(this.list.children)) setClass(c, 'is-selected', c === n);
    }
  }

  reveal(id: string): void {
    this.focusId = id;
    this.paint();
    this.list.querySelector<HTMLElement>(`[data-key="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' });
  }

  private card(): HTMLElement {
    return el(`<section class="fs-panel fs-pub-post">
  <div class="fs-panel-head"><a class="fs-panel-title fs-pub-post-title" data-k="title"></a><span class="fs-pub-head-mid"><span class="fs-badge" data-k="status"></span><span class="fs-note" data-k="when"></span></span>
    <div class="fs-panel-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="all">${icon('publish', 14)}Publish all ready texts</button></div></div>
  <div class="fs-group-body">
    <p class="fs-note is-error" role="alert" data-k="perr" hidden></p>
    <div class="fs-pub-items" data-k="items"><div class="fs-pub-item is-skeleton" data-key="__s"><span class="fs-note">Working out what each platform would get...</span></div></div>
    <p class="fs-note" data-k="noitems" hidden>This post has no texts yet. Add one per platform on the post.</p>
  </div>
</section>`);
  }

  private paintCard(n: HTMLElement, id: string): void {
    const e = this.entries.get(id);
    if (!e) return;
    const p = e.post;
    const t = q<HTMLAnchorElement>(n, '[data-k="title"]');
    t.href = `#/posts/${encodeURIComponent(p.id)}`;
    setText(t, p.title || 'Untitled post');
    const b = q(n, '[data-k="status"]');
    if (b.dataset.st !== p.status) b.dataset.st = p.status;
    setText(b, STATUS_LABEL[p.status]);
    setText(q(n, '[data-k="when"]'), p.publish_at ? `Goes out ${when(p.publish_at)}` : '');
    const all = q<HTMLButtonElement>(n, '[data-act="all"]');
    all.dataset.post = p.id;
    const readyN = (e.plan?.variants ?? []).filter((v) => v.status === 'ready').length;
    all.disabled = !readyN;
    setTitle(all, readyN ? `Publish the ${readyN} ${readyN === 1 ? 'text' : 'texts'} marked ready` : 'Mark a text ready first');
    const perr = q(n, '[data-k="perr"]');
    setText(perr, e.error);
    setHidden(perr, !e.error);
    const items = q(n, '[data-k="items"]');
    if (!e.plan) { setHidden(items, !!e.error); return; }
    setHidden(items, false);
    const bodies = new Map((p.variants ?? []).map((v) => [v.id, v]));
    patchList(items, e.plan.variants, {
      key: (x) => x.variant_id,
      create: (x) => { const r = this.item(); this.paintItem(r, e, x, bodies.get(x.variant_id)); return r; },
      update: (r, x) => this.paintItem(r, e, x, bodies.get(x.variant_id)),
    });
    setHidden(q(n, '[data-k="noitems"]'), e.plan.variants.length > 0);
  }

  private item(): HTMLElement {
    return el(`<div class="fs-pub-item">
  <div class="fs-pub-item-head"><span class="fs-format" data-k="tag"></span><span class="fs-pub-item-name" data-k="name"></span><span class="fs-badge" data-k="vst"></span><span class="fs-pub-count fs-mono" data-k="count"></span>
    <div class="fs-pub-item-tools">
      <label class="fs-pub-switch fs-pub-ready-sw"><input class="fs-switch" type="checkbox" data-act="ready">Ready</label>
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="dry">Dry run</button>
      <button class="fs-btn fs-btn-sm" type="button" data-act="one">${icon('send', 14)}Publish</button>
    </div></div>
  <p class="fs-pub-text" data-k="text"></p>
  <dl class="fs-kv fs-pub-kv"><dt>Account</dt><dd data-k="acct"></dd><dt>File</dt><dd data-k="file"></dd></dl>
  <p class="fs-pub-warn" data-k="silent" role="note" hidden>${icon('warn', 14)}<span data-k="silent-text"></span></p>
  <ul class="fs-pub-problems" data-k="problems"></ul>
  <p class="fs-note" data-k="link" hidden>Posted: <a class="fs-link" target="_blank" rel="noopener noreferrer"></a></p>
  <p class="fs-note fs-pub-item-msg" role="status" aria-live="polite" hidden></p>
</div>`);
  }

  private paintItem(r: HTMLElement, e: Entry, x: PlanItem, v: Variant | undefined): void {
    r.dataset.post = e.post.id;
    const name = x.connector?.name ?? x.connector_name ?? nameOfPlatform(x.platform);
    setText(q(r, '[data-k="tag"]'), PLATFORM_ICON[x.platform] ?? x.platform.toUpperCase());
    setText(q(r, '[data-k="name"]'), x.label ? `${name} · ${x.label}` : name);
    const st = q(r, '[data-k="vst"]');
    if (st.dataset.st !== x.status) st.dataset.st = x.status;
    setText(st, VAR_LABEL[x.status] ?? x.status);
    const cnt = q(r, '[data-k="count"]');
    setText(cnt, x.limit ? `${x.count} / ${x.limit}` : String(x.count));
    setClass(cnt, 'is-over', !!x.limit && x.count > x.limit);
    setTitle(cnt, x.limit ? (x.count > x.limit ? `${x.count - x.limit} over the ${x.limit} limit` : `${x.limit - x.count} left of ${x.limit}`) : 'Characters');
    setText(q(r, '[data-k="text"]'), v?.body ? v.body + (v.link ? `\n${v.link}` : '') : 'No text.');
    setText(q(r, '[data-k="acct"]'), `${x.account ? handleOf(x.account) : 'None'}. ${x.account_note}`);
    const a = x.asset;
    setText(q(r, '[data-k="file"]'), a ? `${a.name} · ${a.aspect || '?'} ${a.kind} · ${a.is_render ? 'the rendered version with sound' : 'not rendered'}${a.has_audio ? '' : ', no sound'}. ${x.asset_note}` : (x.asset_note || 'No file is sent.'));
    const silent = !!a && a.kind === 'video' && !a.has_audio;
    const sw = q(r, '[data-k="silent"]');
    setHidden(sw, !silent);
    if (silent) setText(q(sw, '[data-k="silent-text"]'), `This clip has no sound. ${name} would get it silent. Render the voice-over first if it should be heard.`);
    const probs = x.problems.filter((t) => !(silent && /silent/i.test(t)));
    patchList(q(r, '[data-k="problems"]'), probs.map((t, i) => ({ t, k: `${i}:${t.slice(0, 24)}` })), {
      key: (y) => y.k,
      create: (y) => { const li = el('<li></li>'); setText(li, y.t); return li; },
      update: (li, y) => setText(li, y.t),
    });
    const published = x.status === 'published';
    const link = q(r, '[data-k="link"]');
    const url = v?.remote_url ?? '';
    setHidden(link, !published || !url);
    if (url) { const la = q<HTMLAnchorElement>(link, 'a'); la.href = url; setText(la, url); }
    const busy = e.busy.has(x.variant_id);
    const ready = q<HTMLInputElement>(r, '[data-act="ready"]');
    ready.dataset.variant = x.variant_id;
    if (ready.checked !== (x.status === 'ready')) ready.checked = x.status === 'ready';
    ready.disabled = busy || published || !v;
    ready.setAttribute('aria-label', `Ready to go out on ${name}`);
    setHidden(q(r, '.fs-pub-ready-sw'), published);
    for (const k of ['dry', 'one'] as const) {
      const btn = q<HTMLButtonElement>(r, `[data-act="${k}"]`);
      btn.dataset.variant = x.variant_id;
      btn.disabled = busy || !x.connector || (k === 'one' && published);
      btn.setAttribute('aria-label', `${k === 'dry' ? 'Dry run' : 'Publish'} on ${name}${x.label ? `, ${x.label}` : ''}`);
    }
    setHidden(q(r, '[data-act="one"]'), published);
    const m = e.msgs.get(x.variant_id);
    const msg = q(r, '.fs-pub-item-msg');
    setText(msg, m?.text ?? '');
    setClass(msg, 'is-error', !!m?.error);
    setHidden(msg, !m?.text);
  }

  private find(t: HTMLElement): { e: Entry; x: PlanItem; v: Variant | undefined } | null {
    const pid = t.closest<HTMLElement>('.fs-pub-item')?.dataset.post ?? '';
    const vid = t.dataset.variant ?? '';
    const e = this.entries.get(pid);
    const x = e?.plan?.variants.find((y) => y.variant_id === vid);
    if (!e || !x) return null;
    return { e, x, v: e.post.variants?.find((y) => y.id === vid) };
  }

  private click(ev: MouseEvent): void {
    const b = (ev.target as HTMLElement).closest<HTMLButtonElement>('button[data-act]');
    if (!b) return;
    if (b.dataset.act === 'all') {
      const e = this.entries.get(b.dataset.post ?? '');
      if (e) void publishAll(this.s, e.post.id, { plan: e.plan, post: e.post });
      return;
    }
    const f = this.find(b);
    if (!f) return;
    const dry = b.dataset.act === 'dry';
    f.e.busy.add(f.x.variant_id);
    f.e.msgs.delete(f.x.variant_id);
    this.paint();
    void publishOne(this.s, f.x, f.v?.body ?? '', dry).then((sent) => {
      f.e.busy.delete(f.x.variant_id);
      if (sent && !f.e.msgs.has(f.x.variant_id)) f.e.msgs.set(f.x.variant_id, { text: dry || this.s.dryRun ? 'Dry run on the way...' : 'Publishing...', error: false });
      this.paint();
    });
  }

  private change(ev: Event): void {
    const t = ev.target as HTMLInputElement;
    if (t.dataset.act !== 'ready') return;
    const f = this.find(t);
    if (!f?.v) return;
    void this.setReady(f.e, f.v, t.checked);
  }

  private async setReady(e: Entry, v: Variant, on: boolean): Promise<void> {
    e.busy.add(v.id);
    e.msgs.delete(v.id);
    this.paint();
    try {
      const nv = await act.variant(e.post.id, v, { status: on ? 'ready' : 'draft' });
      e.post = { ...e.post, variants: (e.post.variants ?? []).map((x) => (x.id === nv.id ? nv : x)) };
      if (e.plan) e.plan = { ...e.plan, variants: e.plan.variants.map((x) => (x.variant_id === nv.id ? { ...x, status: nv.status } : x)) };
      this.s.ctx.refreshNav();
    } catch (x) {
      e.msgs.set(v.id, { text: x instanceof ApiError && x.code === 'stale' ? 'Someone else changed this text. It was reloaded; press the switch again.' : `The text did not change. ${sentence(x)}`, error: true });
      if (x instanceof ApiError && x.code === 'stale') {
        try { const p = await load.post(e.post.id); e.post = { ...e.post, ...p }; } catch { e.msgs.set(v.id, { text: 'The text did not change and could not be reloaded. Reload Data and try again.', error: true }); }
      }
    }
    e.busy.delete(v.id);
    this.paint();
    void this.loadPlan(e.post.id);
  }

  say(postId: string, variantId: string, text: string, error = false): void {
    const e = this.entries.get(postId);
    if (!e) return;
    if (text) e.msgs.set(variantId, { text, error }); else e.msgs.delete(variantId);
    this.paint();
  }
}
