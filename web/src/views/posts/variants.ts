import { api, ApiError } from '../../api/client';
import { ROUTES, type PlatformSpec, type Variant } from '../../api/types';
import { trapTab } from '../../ui/kit/dialogs';
import { el, patchList, q, setClass, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { PLATFORM_ICON, copyText, debounce, emptyHtml, grow, growAll, platforms, sentence } from './shared';

type Field = 'label' | 'body' | 'link';
const FIELDS: Field[] = ['label', 'body', 'link'];

interface Card {
  v: Variant;
  node: HTMLElement;
  dirty: Set<Field>;
  inflight: Promise<void> | null;
  stale: boolean;
  save: ReturnType<typeof debounce<[]>>;
  measure: ReturnType<typeof debounce<[]>>;
}

export class Variants {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly addBtn: HTMLButtonElement;
  private readonly pop: HTMLElement;
  private cards = new Map<string, Card>();
  private order: string[] = [];
  private specs: PlatformSpec[] = [];
  postId = '';
  onBusy: () => void = () => undefined;
  onSaved: () => void = () => undefined;
  lastFocused = '';

  constructor(private readonly ctx: ViewContext) {
    this.root = el(`<section class="fs-section fs-posts-variants" aria-label="Variants">
  <div class="fs-section-head"><h2 class="fs-section-title">Variants</h2><span class="fs-badge is-count" data-k="n">0</span>
    <div class="fs-section-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="add" aria-haspopup="true" aria-expanded="false">${icon('plus', 14)}Add variant</button></div></div>
  <div class="fs-posts-var-list"></div>
  ${emptyHtml('posts', 'No variants yet', 'A variant is the text one platform gets. Add one for each place this post goes.')}
</section>`);
    this.list = q(this.root, '.fs-posts-var-list');
    this.addBtn = q<HTMLButtonElement>(this.root, '[data-act="add"]');
    this.pop = el('<div class="fs-pop fs-posts-add-pop" role="menu" aria-label="Platforms" hidden><div class="fs-pop-head">Add a variant for</div><div class="fs-posts-add-list"></div></div>');
    document.getElementById('overlay-root')?.append(this.pop);
    this.addBtn.addEventListener('click', () => (this.pop.hidden ? this.openAdd() : this.closeAdd()));
    this.pop.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-platform]');
      if (b?.dataset.platform) { this.closeAdd(); void this.add(b.dataset.platform); }
    });
    this.pop.addEventListener('keydown', (e) => {
      const items = Array.from(this.pop.querySelectorAll<HTMLButtonElement>('button'));
      const at = items.indexOf(document.activeElement as HTMLButtonElement);
      if (e.key === 'Escape') { e.preventDefault(); this.closeAdd(); this.addBtn.focus(); }
      else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); items[(at + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus(); }
      else trapTab(this.pop, e);
    });
    document.addEventListener('pointerdown', (e) => { if (!this.pop.hidden && !this.pop.contains(e.target as Node) && !this.addBtn.contains(e.target as Node)) this.closeAdd(); }, true);
    this.list.addEventListener('focusin', (e) => { const c = (e.target as HTMLElement).closest<HTMLElement>('.fs-posts-var'); if (c?.dataset.key) this.lastFocused = c.dataset.key; });
    void platforms().then((p) => { this.specs = p; for (const c of this.cards.values()) this.paint(c); });
  }

  get busy(): boolean { for (const c of this.cards.values()) if (c.dirty.size || c.inflight) return true; return false; }
  get count(): number { return this.order.length; }
  variants(): Variant[] { return this.order.map((id) => this.cards.get(id)?.v).filter((v): v is Variant => !!v); }
  current(): Variant | null { return this.cards.get(this.lastFocused)?.v ?? null; }

  set(list: Variant[], force = false): void {
    const seen = new Set(list.map((v) => v.id));
    for (const [id, c] of this.cards) if (!seen.has(id)) { c.save.cancel(); c.measure.cancel(); this.cards.delete(id); }
    for (const v of list) {
      const c = this.cards.get(v.id);
      if (!c) continue;
      if (force) { c.dirty.clear(); c.stale = false; c.save.cancel(); }
      if (v.rev > c.v.rev && !c.dirty.size && !c.inflight) { c.v = v; this.fill(c, force); }
      else if (force) { c.v = v; this.fill(c, true); }
      else c.v = { ...c.v, position: v.position, status: v.status };
    }
    this.order = list.map((v) => v.id);
    patchList(this.list, list, {
      key: (v) => v.id,
      create: (v) => this.create(v).node,
      update: (_n, v) => { const c = this.cards.get(v.id); if (c) this.paint(c); },
    });
    setText(q(this.root, '[data-k="n"]'), String(list.length));
    setHidden(q(this.root, ':scope > .fs-empty'), list.length > 0);
    growAll(this.list);
  }

  private create(v: Variant): Card {
    const node = el(`<section class="fs-panel fs-posts-var">
  <div class="fs-panel-head"><span class="fs-panel-title" data-k="pname"></span><span></span>
    <div class="fs-panel-tools"><label class="fs-posts-var-ready" data-k="ready-wrap"><input class="fs-switch" type="checkbox" data-k="ready">Ready</label><button class="fs-btn fs-btn-sm" type="button" data-act="x-open" hidden>${icon('external', 14)}Open in X</button><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="x-copy" hidden>${icon('copy', 14)}Copy link</button><button class="fs-icon-btn is-sm" type="button" data-act="delete">${icon('trash', 14)}</button></div></div>
  <div class="fs-group-body">
    <input class="fs-input fs-posts-var-label" type="text" data-f="label" placeholder="Label, to tell versions apart" spellcheck="false">
    <textarea class="fs-input fs-posts-var-body" data-f="body" rows="4"></textarea>
    <div class="fs-posts-var-foot"><label class="fs-posts-var-link">${icon('link', 14)}<input class="fs-input is-mono" type="url" data-f="link" placeholder="Link added after the text" spellcheck="false"></label><span class="fs-posts-count fs-mono" aria-live="polite"></span></div>
    <p class="fs-note fs-posts-var-msg" role="status" hidden></p>
    <p class="fs-note" data-k="published" hidden>Published: <a class="fs-link" target="_blank" rel="noopener noreferrer"></a></p>
  </div>
</section>`);
    const c: Card = {
      v, node, dirty: new Set(), inflight: null, stale: false,
      save: debounce(() => void this.save(c), 1500),
      measure: debounce(() => void this.measure(c), 300),
    };
    this.cards.set(v.id, c);
    node.addEventListener('input', (e) => {
      const f = (e.target as HTMLElement).dataset.f as Field | undefined;
      if (!f) return;
      c.dirty.add(f);
      this.onBusy();
      if (f !== 'label') c.measure();
      if (f === 'body') grow(e.target as HTMLTextAreaElement);
      c.save();
    });
    node.addEventListener('focusout', (e) => { if ((e.target as HTMLElement).dataset.f && c.dirty.size) { c.save.cancel(); void this.save(c); } });
    node.addEventListener('click', (e) => {
      const act = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act;
      if (act === 'delete') void this.remove(c);
      else if (act === 'x-open') void this.compose(c, true);
      else if (act === 'x-copy') void this.compose(c, false);
      else if (act === 'reload') void this.reloadOne(c);
    });
    node.addEventListener('change', (e) => { const t = e.target as HTMLInputElement; if (t.dataset.k === 'ready') void this.setReady(c, t.checked); });
    this.fill(c, true);
    return c;
  }

  private spec(c: Card): PlatformSpec | undefined { return this.specs.find((s) => s.id === c.v.platform); }

  private fill(c: Card, force: boolean): void {
    for (const f of FIELDS) {
      const input = q<HTMLInputElement | HTMLTextAreaElement>(c.node, `[data-f="${f}"]`);
      if (input.value !== c.v[f] && (force || document.activeElement !== input)) input.value = c.v[f];
    }
    grow(q<HTMLTextAreaElement>(c.node, '[data-f="body"]'));
    this.paint(c);
  }

  private paint(c: Card): void {
    const s = this.spec(c);
    const name = s?.name ?? c.v.platform;
    setText(q(c.node, '[data-k="pname"]'), name);
    const titled = c.v.platform === 'youtube' ? 100 : c.v.platform === 'reddit' ? 300 : 0;
    const label = q<HTMLInputElement>(c.node, '[data-f="label"]');
    const hint = titled ? `Title shown on ${name}, up to ${titled} characters. Empty uses the post title` : 'Label, to tell versions apart';
    if (label.placeholder !== hint) label.placeholder = hint;
    label.setAttribute('aria-label', titled ? `Title shown on ${name}` : `Label for this ${name} variant`);
    q(c.node, '[data-f="body"]').setAttribute('aria-label', `Text for ${name}`);
    q(c.node, '[data-f="link"]').setAttribute('aria-label', `Link for ${name}`);
    const del = q(c.node, '[data-act="delete"]');
    del.setAttribute('aria-label', `Delete this ${name} variant`);
    setTitle(del, 'Delete variant');
    setHidden(q(c.node, '[data-act="x-open"]'), c.v.platform !== 'x');
    setHidden(q(c.node, '[data-act="x-copy"]'), c.v.platform !== 'x');
    const ready = q<HTMLInputElement>(c.node, '[data-k="ready"]');
    if (ready.checked !== (c.v.status === 'ready')) ready.checked = c.v.status === 'ready';
    ready.setAttribute('aria-label', `This ${name} text is ready to go out`);
    setHidden(q(c.node, '[data-k="ready-wrap"]'), c.v.status === 'published');
    const pub = q(c.node, '[data-k="published"]');
    setHidden(pub, c.v.status !== 'published' || !c.v.remote_url);
    const a = q<HTMLAnchorElement>(pub, 'a');
    if (c.v.remote_url && a.getAttribute('href') !== c.v.remote_url) { a.href = c.v.remote_url; setText(a, c.v.remote_url); }
    this.paintCount(c);
  }

  private async setReady(c: Card, on: boolean): Promise<void> {
    if (c.inflight) await c.inflight;
    const box = q<HTMLInputElement>(c.node, '[data-k="ready"]');
    box.disabled = true;
    try {
      c.v = await api.put<Variant>(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/variants/${encodeURIComponent(c.v.id)}`, { rev: c.v.rev, status: on ? 'ready' : 'draft' });
      this.msg(c, '', false);
      this.onSaved();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'stale') { c.stale = true; this.msg(c, 'Someone else changed this variant. Reload it, then set Ready again.', true, true); }
      else this.msg(c, `Ready did not change. ${sentence(e)}`, true);
    }
    box.disabled = false;
    this.paint(c);
  }

  private paintCount(c: Card): void {
    const n = c.v.count;
    const lim = c.v.limit || this.spec(c)?.text_limit || 0;
    const el2 = q(c.node, '.fs-posts-count');
    setText(el2, lim ? `${n} / ${lim}` : String(n));
    setTitle(el2, lim ? (n > lim ? `${n - lim} over the ${lim} limit` : `${lim - n} left of ${lim}`) : 'Characters');
    setClass(el2, 'is-warn', !!lim && n <= lim && n >= lim * 0.9);
    setClass(el2, 'is-over', !!lim && n > lim);
    setClass(q(c.node, '[data-f="body"]'), 'is-bad', !!lim && n > lim);
  }

  private value(c: Card, f: Field): string { return q<HTMLInputElement | HTMLTextAreaElement>(c.node, `[data-f="${f}"]`).value; }

  private msg(c: Card, text: string, error: boolean, reload = false): void {
    const m = q(c.node, '.fs-posts-var-msg');
    m.replaceChildren(document.createTextNode(text));
    if (reload) { const b = el(`<button class="fs-btn fs-btn-sm" type="button" data-act="reload">Reload</button>`); m.append(' ', b); }
    setClass(m, 'is-error', error);
    setHidden(m, !text);
  }

  private async measure(c: Card): Promise<void> {
    try {
      const out = await api.post<{ count: number; limit: number }>(`${ROUTES.posts}/measure`, { platform: c.v.platform, body: this.value(c, 'body'), link: this.value(c, 'link') });
      c.v = { ...c.v, count: out.count, limit: out.limit };
      this.paintCount(c);
    } catch { return; }
  }

  async flush(): Promise<boolean> {
    let ok = true;
    for (const c of this.cards.values()) { c.save.cancel(); if (!(await this.save(c))) ok = false; }
    return ok;
  }

  private async save(c: Card): Promise<boolean> {
    if (c.inflight) await c.inflight;
    if (c.stale) return false;
    if (!c.dirty.size) return true;
    const sent: Partial<Record<Field, string>> = {};
    for (const f of c.dirty) sent[f] = this.value(c, f);
    c.dirty.clear();
    let ok = true;
    c.inflight = (async () => {
      try {
        const v = await api.put<Variant>(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/variants/${encodeURIComponent(c.v.id)}`, { rev: c.v.rev, ...sent });
        c.v = v;
        for (const f of FIELDS) if (sent[f] !== undefined && this.value(c, f) !== v[f]) c.dirty.add(f);
        this.paintCount(c);
        this.msg(c, '', false);
        this.onSaved();
      } catch (e) {
        ok = false;
        for (const f of Object.keys(sent) as Field[]) c.dirty.add(f);
        if (e instanceof ApiError && e.code === 'stale') { c.stale = true; this.msg(c, 'Someone else changed this variant while you were typing. Your text is kept here until you reload.', true, true); }
        else this.msg(c, `Not saved. ${sentence(e)}`, true);
      }
    })();
    this.onBusy();
    await c.inflight;
    c.inflight = null;
    this.onBusy();
    if (c.dirty.size && !c.stale && ok) c.save();
    return ok;
  }

  private async reloadOne(c: Card): Promise<void> {
    try {
      const list = await api.get<{ variants?: Variant[] }>(`${ROUTES.posts}/${encodeURIComponent(this.postId)}`);
      const v = list.variants?.find((x) => x.id === c.v.id);
      if (!v) return;
      c.dirty.clear();
      c.stale = false;
      c.v = v;
      this.fill(c, true);
      this.msg(c, '', false);
      this.onBusy();
    } catch (e) { this.msg(c, `The variant could not reload. ${sentence(e)}`, true, true); }
  }

  private openAdd(): void {
    const list = q(this.pop, '.fs-posts-add-list');
    patchList(list, this.specs, {
      key: (s) => s.id,
      create: (s) => { const b = el(`<button class="fs-menu-item" type="button" role="menuitem"><span class="fs-format"></span><span class="fs-menu-label"></span><span class="fs-menu-keys"></span></button>`); b.dataset.platform = s.id; setText(q(b, '.fs-format'), PLATFORM_ICON[s.id] ?? s.id.toUpperCase()); setText(q(b, '.fs-menu-label'), s.name); setText(q(b, '.fs-menu-keys'), s.text_limit ? `${s.text_limit}` : ''); return b; },
      update: () => undefined,
    });
    if (!this.specs.length) { this.ctx.toast('The list of platforms did not load. Try again in a moment.', 'error'); void platforms().then((p) => { this.specs = p; }); return; }
    setHidden(this.pop, false);
    this.addBtn.setAttribute('aria-expanded', 'true');
    const r = this.addBtn.getBoundingClientRect();
    const h = this.pop.offsetHeight, w = this.pop.offsetWidth;
    this.pop.style.left = `${Math.round(Math.max(4, Math.min(r.right - w, window.innerWidth - w - 4)))}px`;
    this.pop.style.top = `${Math.round(r.bottom + 4 + h <= window.innerHeight - 4 ? r.bottom + 4 : Math.max(4, r.top - 4 - h))}px`;
    this.pop.querySelector<HTMLButtonElement>('button')?.focus();
  }

  private closeAdd(): void { setHidden(this.pop, true); this.addBtn.setAttribute('aria-expanded', 'false'); }

  openAddMenu(): void { this.addBtn.scrollIntoView({ block: 'nearest' }); this.openAdd(); }

  async add(platform: string, from?: Variant): Promise<void> {
    const taken = new Set(this.variants().filter((v) => v.platform === platform).map((v) => v.label));
    let label = from ? `${from.label || 'Copy'}` : '';
    for (let i = 2; taken.has(label); i++) label = from ? `${from.label || 'Copy'} ${i}` : `Version ${i}`;
    try {
      const body: Record<string, unknown> = { platform, label };
      if (from) { body.body = from.body; body.link = from.link; body.asset_id = from.asset_id; }
      const v = await api.post<Variant>(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/variants`, body);
      this.set([...this.variants(), v]);
      this.cards.get(v.id)?.node.querySelector<HTMLTextAreaElement>('[data-f="body"]')?.focus();
    } catch (e) { this.ctx.toast(`The variant was not added. ${sentence(e)}`, 'error'); }
  }

  async remove(c: Card | null = this.cards.get(this.lastFocused) ?? null): Promise<void> {
    if (!c) return;
    const name = this.spec(c)?.name ?? c.v.platform;
    const ok = await this.ctx.confirm('Delete this variant?', `The ${name} text${c.v.label ? ` "${c.v.label}"` : ''} goes away for good.`, 'Delete', true);
    if (!ok) return;
    try {
      c.save.cancel();
      await api.del(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/variants/${encodeURIComponent(c.v.id)}`);
      this.set(this.variants().filter((v) => v.id !== c.v.id));
      this.onBusy();
    } catch (e) { this.ctx.toast(`The variant is still there. ${sentence(e)}`, 'error'); }
  }

  duplicate(): void { const v = this.current(); if (v) void this.add(v.platform, v); }

  async checkAll(): Promise<string> {
    await Promise.all([...this.cards.values()].map((c) => this.measure(c)));
    const over = [...this.cards.values()].filter((c) => c.v.limit && c.v.count > c.v.limit);
    if (!this.cards.size) return 'This post has no variants to check.';
    return over.length ? `${over.length} ${over.length === 1 ? 'variant is' : 'variants are'} over the limit: ${over.map((c) => this.spec(c)?.name ?? c.v.platform).join(', ')}.` : 'Every variant fits its platform.';
  }

  private async compose(c: Card, open: boolean): Promise<void> {
    const win = open ? window.open('about:blank', '_blank') : null;
    if (win) win.opener = null;
    c.save.cancel();
    await this.save(c);
    try {
      const out = await api.get<{ url: string }>(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/compose/x?variant=${encodeURIComponent(c.v.id)}`);
      if (open) {
        if (win) win.location.href = out.url;
        else this.ctx.toast('The browser blocked the new tab. Use Copy link and paste it into the address bar.', 'error');
      } else {
        this.ctx.toast((await copyText(out.url)) ? 'The X link is copied.' : 'The browser did not allow copying.', 'info');
      }
    } catch (e) {
      win?.close();
      this.ctx.toast(`The X link could not be made. ${sentence(e)}`, 'error');
    }
  }
}
