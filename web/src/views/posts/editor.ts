import { api, ApiError } from '../../api/client';
import { ROUTES, type Post, type PostPatch, type PostStatus } from '../../api/types';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setClass, setHidden, setText, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { ClipStrip } from './clips';
import { fillOptions } from './library';
import { stopAll } from './media';
import { MOVE_LABEL, NEXT, STATUS_LABEL, apps, debounce, summary, emptyHtml, fromLocalInput, grow, growAll, isStatus, rememberDetail, sentence, toLocalInput, when } from './shared';
import { Variants } from './variants';

type Field = 'title' | 'app_id' | 'series' | 'caption';
const FIELDS: Field[] = ['title', 'app_id', 'series', 'caption'];

export interface EditorHooks {
  requestReview(postId: string): void;
  changed(post: Post): void;
  tab(post: Post, saving: boolean): void;
}

export class Editor {
  readonly root: HTMLElement;
  readonly clips: ClipStrip;
  readonly variants: Variants;
  post: Post | null = null;
  private readonly dirty = new Set<Field>();
  private inflight: Promise<void> | null = null;
  private stale = false;
  private savedAt = 0;
  private error = '';
  private readonly later = debounce(() => void this.save(), 1200);
  private readonly appSel: HTMLSelectElement;
  private readonly when: HTMLInputElement;

  constructor(readonly id: string, private readonly ctx: ViewContext, private readonly hooks: EditorHooks) {
    this.root = el(`<div class="fs-page fs-posts-ed" hidden>
  <div class="fs-posts-ed-top">
    <a class="fs-link" href="#/posts">${icon('chevronLeft', 14)}All posts</a>
    <span class="fs-note fs-posts-saved" role="status" aria-live="polite">&nbsp;</span>
  </div>
  <div class="fs-posts-banner" role="alert" hidden><span class="fs-posts-banner-text"></span><button class="fs-btn fs-btn-sm" type="button" data-act="reload">Reload</button></div>
  <div class="fs-posts-ed-missing">${emptyHtml('posts', 'This post is not here', 'It may have been deleted. Go back to all posts to pick another one.', '<a class="fs-btn fs-btn-sm" href="#/posts">All posts</a>')}</div>
  <div class="fs-posts-ed-body">
    <div class="fs-posts-ed-head">
      <textarea class="fs-posts-title-input" data-f="title" rows="1" placeholder="Title" aria-label="Title" spellcheck="true"></textarea>
      <div class="fs-posts-status-row"><span class="fs-badge" data-k="status"></span><span class="fs-note" data-k="when"></span><div class="fs-posts-moves" role="group" aria-label="Move the post"></div></div>
    </div>
    <div class="fs-posts-meta">
      <label class="fs-field is-stack"><span>App</span><select data-f="app_id" aria-label="App"><option value="">No app</option></select></label>
      <label class="fs-field is-stack"><span>Series</span><input class="fs-input" type="text" data-f="series" list="fs-posts-series-${id}" spellcheck="false" placeholder="No series"><datalist id="fs-posts-series-${id}"></datalist></label>
      <label class="fs-field is-stack fs-posts-when" hidden><span>Publish at</span><input class="fs-input is-mono" type="datetime-local" data-k="publish_at"></label>
    </div>
    <p class="fs-note is-error fs-posts-move-msg" role="alert" hidden></p>
    <section class="fs-section" aria-label="Caption">
      <div class="fs-section-head"><h2 class="fs-section-title">Caption</h2><span class="fs-note" data-k="cap-count"></span></div>
      <textarea class="fs-input fs-posts-caption" data-f="caption" rows="6" aria-label="Caption" placeholder="The words that go with the post everywhere."></textarea>
    </section>
  </div>
</div>`);
    this.appSel = q<HTMLSelectElement>(this.root, 'select[data-f="app_id"]');
    this.when = q<HTMLInputElement>(this.root, '[data-k="publish_at"]');
    enhanceSelect(this.appSel, { search: 'Find an app' });
    this.clips = new ClipStrip(ctx);
    this.clips.postId = id;
    this.clips.onChange = () => void this.refresh();
    this.variants = new Variants(ctx);
    this.variants.postId = id;
    this.variants.onBusy = () => this.paintSaved();
    this.variants.onSaved = () => { this.savedAt = Date.now(); };
    q(this.root, '.fs-posts-ed-body').append(this.clips.root, this.variants.root);

    const body = q(this.root, '.fs-posts-ed-body');
    body.addEventListener('input', (e) => {
      const t = e.target as HTMLElement;
      const f = t.dataset.f as Field | undefined;
      if (!f || !FIELDS.includes(f) || t.closest('.fs-posts-var')) return;
      this.dirty.add(f);
      if (f === 'title') this.fitTitle();
      if (f === 'caption') { this.paintCaption(); grow(t as HTMLTextAreaElement); }
      this.paintSaved();
      this.later();
    });
    body.addEventListener('focusout', (e) => {
      const t = e.target as HTMLElement;
      if (t.dataset.f && !t.closest('.fs-posts-var') && this.dirty.size) { this.later.cancel(); void this.save(); }
    });
    this.appSel.addEventListener('change', () => { this.dirty.add('app_id'); this.later.cancel(); void this.save(); });
    q(this.root, '.fs-posts-title-input').addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); q<HTMLTextAreaElement>(this.root, '.fs-posts-caption').focus(); } });
    q(this.root, '[data-act="reload"]').addEventListener('click', () => void this.refresh(true));
    q(this.root, '.fs-posts-moves').addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-to]');
      if (b?.dataset.to) void this.move(b.dataset.to as PostStatus);
    });
    this.when.addEventListener('change', () => { if (this.post?.status === 'scheduled') void this.saveWhen(); });
  }

  get busy(): boolean { return this.dirty.size > 0 || !!this.inflight || this.variants.busy; }

  async load(): Promise<void> {
    await this.refresh(true);
    void apps().then((list) => { fillOptions(this.appSel, 'No app', list.map((a) => ({ v: a.id, t: a.name }))); if (this.post) setValue(this.appSel, this.post.app_id); });
    void summary().then((sum) => {
      const dl = q(this.root, 'datalist');
      const series = sum.series.map((x) => x.series).filter(Boolean);
      dl.replaceChildren(...series.map((s) => { const o = document.createElement('option'); o.value = s; return o; }));
    }).catch(() => undefined);
  }

  show(): void { setHidden(this.root, false); this.fitTitle(); growAll(this.root); }
  hide(): void { setHidden(this.root, true); stopAll(this.root); void this.flush(); }

  async refresh(force = false): Promise<void> {
    try {
      const p = await api.get<Post>(`${ROUTES.posts}/${encodeURIComponent(this.id)}`);
      rememberDetail(p);
      setHidden(q(this.root, '.fs-posts-ed-missing .fs-empty'), true);
      setHidden(q(this.root, '.fs-posts-ed-body'), false);
      if (force) { this.dirty.clear(); this.later.cancel(); this.stale = false; this.error = ''; setHidden(q(this.root, '.fs-posts-banner'), true); }
      const first = !this.post;
      const newer = !this.post || p.rev > this.post.rev;
      if (force || first || (newer && !this.dirty.size && !this.inflight)) { this.post = p; this.fill(force || first); }
      else if (this.post) this.post = { ...this.post, status: p.status, publish_at: p.publish_at, updated_at: p.updated_at, variants: p.variants ?? [], assets: p.assets ?? [] };
      this.clips.set(p.assets ?? []);
      this.variants.set(p.variants ?? [], force);
      this.paintStatus();
      this.paintSaved();
      if (this.post) this.hooks.changed(this.post);
    } catch (e) {
      if (isStatus(e, 404)) {
        setHidden(q(this.root, '.fs-posts-ed-missing .fs-empty'), false);
        setHidden(q(this.root, '.fs-posts-ed-body'), true);
        this.post = null;
        return;
      }
      this.error = `The post could not load. ${sentence(e)}`;
      this.paintSaved();
    }
  }

  private fill(force: boolean): void {
    const p = this.post;
    if (!p) return;
    for (const f of FIELDS) {
      const input = q<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(this.root, `[data-f="${f}"]`);
      if (input.value !== p[f] && (force || document.activeElement !== input)) input.value = p[f];
    }
    if (document.activeElement !== this.when) this.when.value = toLocalInput(p.publish_at);
    this.fitTitle();
    this.paintCaption();
    grow(q<HTMLTextAreaElement>(this.root, '.fs-posts-caption'));
  }

  private fitTitle(): void {
    const t = q<HTMLTextAreaElement>(this.root, '.fs-posts-title-input');
    if (this.root.hidden) return;
    t.style.height = 'auto';
    t.style.height = `${t.scrollHeight}px`;
  }

  private paintCaption(): void {
    const v = q<HTMLTextAreaElement>(this.root, '.fs-posts-caption').value;
    setText(q(this.root, '[data-k="cap-count"]'), `${[...v].length} characters`);
  }

  private paintStatus(): void {
    const p = this.post;
    if (!p) return;
    const badge = q(this.root, '[data-k="status"]');
    if (badge.dataset.st !== p.status) badge.dataset.st = p.status;
    setText(badge, STATUS_LABEL[p.status]);
    setText(q(this.root, '[data-k="when"]'), p.status === 'scheduled' || p.status === 'published' ? (p.publish_at ? `${p.status === 'published' ? 'Went out' : 'Goes out'} ${when(p.publish_at)}` : '') : '');
    const moves = NEXT[p.status];
    patchList(q(this.root, '.fs-posts-moves'), moves, {
      key: (s) => s,
      create: (s) => { const b = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button"></button>`); b.dataset.to = s; setText(b, MOVE_LABEL[s]); return b; },
      update: () => undefined,
    });
    for (const b of Array.from(this.root.querySelectorAll<HTMLButtonElement>('.fs-posts-moves button'))) b.className = `fs-btn fs-btn-sm${b.dataset.to === 'archived' ? ' fs-btn-ghost' : ''}`;
    setHidden(q(this.root, '.fs-posts-when'), p.status !== 'approved' && p.status !== 'scheduled');
  }

  private paintSaved(): void {
    const n = q(this.root, '.fs-posts-saved');
    const busy = this.busy;
    setClass(n, 'is-error', !!this.error && !this.stale);
    setText(n, this.stale ? 'Not saved' : this.error ? this.error : this.inflight ? 'Saving...' : busy ? 'Unsaved changes' : this.savedAt ? `Saved ${new Date(this.savedAt).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}` : 'All changes saved');
    if (this.post) this.hooks.tab(this.post, busy);
  }

  async flush(): Promise<boolean> {
    this.later.cancel();
    const a = await this.save();
    const b = await this.variants.flush();
    return a && b;
  }

  private value(f: Field): string { return q<HTMLInputElement>(this.root, `[data-f="${f}"]`).value; }

  async save(): Promise<boolean> {
    if (this.inflight) await this.inflight;
    if (this.stale || !this.post) return false;
    if (!this.dirty.size) return true;
    if (this.dirty.has('title') && !this.value('title').trim()) { this.error = 'A post needs a title before it can be saved.'; this.paintSaved(); return false; }
    const body: PostPatch = { rev: this.post.rev };
    const sent: Partial<Record<Field, string>> = {};
    for (const f of this.dirty) { const v = this.value(f); sent[f] = v; body[f] = v; }
    this.dirty.clear();
    let ok = true;
    this.inflight = (async () => {
      try {
        const p = await api.patch<Post>(`${ROUTES.posts}/${encodeURIComponent(this.id)}`, body as unknown as Record<string, unknown>);
        this.post = { ...p, variants: p.variants ?? this.post?.variants ?? [], assets: p.assets ?? this.post?.assets ?? [] };
        for (const f of FIELDS) if (sent[f] !== undefined && this.value(f) !== p[f]) this.dirty.add(f);
        this.savedAt = Date.now();
        this.error = '';
        this.paintStatus();
        this.hooks.changed(this.post);
      } catch (e) {
        ok = false;
        for (const f of Object.keys(sent) as Field[]) this.dirty.add(f);
        if (e instanceof ApiError && e.code === 'stale') this.showStale();
        else this.error = `Not saved. ${sentence(e)}`;
      }
    })();
    this.paintSaved();
    await this.inflight;
    this.inflight = null;
    this.paintSaved();
    if (ok && this.dirty.size) this.later();
    return ok;
  }

  private showStale(): void {
    this.stale = true;
    setText(q(this.root, '.fs-posts-banner-text'), 'Someone else saved this post while you were editing, so your last change was not saved. Reload to see their version. Copy anything you want to keep first.');
    setHidden(q(this.root, '.fs-posts-banner'), false);
  }

  private moveMsg(text: string): void { const m = q(this.root, '.fs-posts-move-msg'); setText(m, text); setHidden(m, !text); }

  async move(to: PostStatus): Promise<void> {
    if (!this.post) return;
    this.moveMsg('');
    if (to === 'in_review') { await this.flush(); this.hooks.requestReview(this.id); return; }
    if (!(await this.flush())) { this.moveMsg('Save your changes first. The post did not move.'); return; }
    if (to === 'scheduled') {
      const at = fromLocalInput(this.when.value);
      if (!at || at <= Date.now()) { this.moveMsg('Pick a publish time in the future first, then press Schedule again.'); this.when.focus(); return; }
      if (at !== this.post.publish_at && !(await this.saveWhen())) return;
    }
    if (to === 'archived' && !(await this.ctx.confirm('Archive this post?', 'It leaves the working lists. You can bring it back to draft at any time.', 'Archive'))) return;
    try {
      const p = await api.post<Post>(`${ROUTES.posts}/${encodeURIComponent(this.id)}/status`, { status: to, rev: this.post.rev });
      this.post = { ...this.post, ...p, variants: this.post.variants ?? [], assets: this.post.assets ?? [] };
      this.paintStatus();
      this.hooks.changed(this.post);
      this.ctx.toast(`The post is now ${STATUS_LABEL[p.status].toLowerCase()}.`);
    } catch (e) {
      if (e instanceof ApiError && e.code === 'stale') { this.showStale(); return; }
      this.moveMsg(`The post did not move. ${sentence(e)}`);
    }
  }

  private async saveWhen(): Promise<boolean> {
    if (!this.post) return false;
    const at = fromLocalInput(this.when.value);
    if (this.inflight) await this.inflight;
    try {
      const p = await api.patch<Post>(`${ROUTES.posts}/${encodeURIComponent(this.id)}`, { rev: this.post.rev, publish_at: at });
      this.post = { ...this.post, ...p, variants: this.post.variants ?? [], assets: this.post.assets ?? [] };
      this.paintStatus();
      this.moveMsg('');
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.code === 'stale') this.showStale();
      else this.moveMsg(`The time was not saved. ${sentence(e)}`);
      return false;
    }
  }

  focusWhen(): void { setHidden(q(this.root, '.fs-posts-when'), false); this.when.focus(); }
}
