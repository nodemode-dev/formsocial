import { api } from '../../api/client';
import { ROUTES, type App, type Post, type PostStatus } from '../../api/types';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setClass, setHidden, setText, setTitle, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { paintPlayer, playerBox } from './media';
import { PLATFORM_ICON, STATUSES, STATUS_LABEL, ago, allPosts, apps, debounce, emptyHtml, isStatus, postDetail, ratio, sentence, sizeLabel } from './shared';

const PAGE = 30;

interface Filters { status: PostStatus | ''; app: string; series: string; q: string }

export class Library {
  readonly root: HTMLElement;
  private readonly rows: HTMLElement;
  private readonly more: HTMLButtonElement;
  private readonly search: HTMLInputElement;
  private readonly appSel: HTMLSelectElement;
  private readonly seriesSel: HTMLSelectElement;
  private items: Post[] = [];
  private next = '';
  private seq = 0;
  private appNames = new Map<string, string>();
  private filters: Filters = { status: '', app: '', series: '', q: '' };
  private loaded = false;
  private optionsLoaded = false;
  private dirty = false;
  visible = false;

  constructor(ctx: ViewContext, private readonly actions: { newPost(): void; importer(): void }) {
    this.root = el(`<div class="fs-page fs-posts-lib">
  <div class="fs-page-head">
    <div><h1 class="fs-page-title">Posts</h1><p class="fs-page-sub" data-k="sub">&nbsp;</p></div>
    <div class="fs-page-actions"><button class="fs-btn" type="button" data-act="import" hidden>${icon('upload', 14)}Import</button><button class="fs-btn fs-btn-primary" type="button" data-act="new">${icon('plus', 14)}New post</button></div>
  </div>
  <div class="fs-posts-filters">
    <div class="fs-seg fs-posts-seg" role="group" aria-label="Status"><button type="button" aria-pressed="true" data-st="">All</button>${STATUSES.map((s) => `<button type="button" aria-pressed="false" data-st="${s}">${STATUS_LABEL[s]}</button>`).join('')}</div>
    <select class="fs-posts-filter" aria-label="App"><option value="">Every app</option></select>
    <select class="fs-posts-filter" aria-label="Series"><option value="">Every series</option></select>
    <label class="fs-search fs-posts-search">${icon('search', 14)}<input type="search" placeholder="Find posts by title or caption" aria-label="Find posts"></label>
  </div>
  <p class="fs-note is-error fs-posts-error" role="alert" hidden></p>
  <div class="fs-table fs-posts-table">
    <div class="fs-table-head"><span></span><span>Title</span><span>Status</span><span>Platforms</span><span>Clips</span><span>Updated</span></div>
    <div class="fs-posts-rows">${[1, 2, 3, 4, 5].map((i) => `<div class="fs-table-row is-skeleton" data-key="__s${i}"><span class="fs-posts-thumb"></span><span class="fs-cell is-title">&nbsp;</span><span></span><span></span><span></span><span></span></div>`).join('')}</div>
    ${emptyHtml('posts', 'No posts match', 'Change the filters, or start one with New post.')}
  </div>
  <div class="fs-posts-more"><button class="fs-btn" type="button" data-act="more" hidden>Load more</button></div>
</div>`);
    this.rows = q(this.root, '.fs-posts-rows');
    this.more = q<HTMLButtonElement>(this.root, '[data-act="more"]');
    this.search = q<HTMLInputElement>(this.root, '.fs-posts-search input');
    const sels = this.root.querySelectorAll<HTMLSelectElement>('select');
    this.appSel = sels[0] as HTMLSelectElement;
    this.seriesSel = sels[1] as HTMLSelectElement;
    setHidden(q(this.root, '[data-act="import"]'), ctx.user.role !== 'owner');

    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (act === 'new') this.actions.newPost();
      else if (act === 'import') this.actions.importer();
      else if (act === 'more') void this.load(false);
      const seg = t.closest<HTMLButtonElement>('.fs-posts-seg button');
      if (seg) this.setFilter({ status: (seg.dataset.st ?? '') as PostStatus | '' });
    });
    const typed = debounce(() => this.setFilter({ q: this.search.value.trim() }), 300);
    this.search.addEventListener('input', () => typed());
    this.search.addEventListener('keydown', (e) => { if (e.key === 'Enter') typed.flush(); });
    enhanceSelect(this.appSel, { search: 'Find an app' });
    enhanceSelect(this.seriesSel);
    this.appSel.addEventListener('change', () => this.setFilter({ app: this.appSel.value }));
    this.seriesSel.addEventListener('change', () => this.setFilter({ series: this.seriesSel.value }));
  }

  focusSearch(): void { this.search.focus(); this.search.select(); }

  show(status?: string): void {
    this.visible = true;
    if (!this.optionsLoaded) { this.optionsLoaded = true; void this.loadOptions(); }
    if (status !== undefined && (status === '' || (STATUSES as string[]).includes(status)) && status !== this.filters.status) { this.setFilter({ status: status as PostStatus | '' }); return; }
    if (!this.loaded || this.dirty) { this.dirty = false; this.loaded = true; void this.load(true); }
  }

  reload(): void { void this.loadOptions(); void this.load(true); }

  private setFilter(f: Partial<Filters>): void {
    this.filters = { ...this.filters, ...f };
    for (const b of Array.from(this.root.querySelectorAll<HTMLButtonElement>('.fs-posts-seg button'))) {
      const on = (b.dataset.st ?? '') === this.filters.status;
      if (b.getAttribute('aria-pressed') !== String(on)) b.setAttribute('aria-pressed', String(on));
    }
    setValue(this.appSel, this.filters.app);
    setValue(this.seriesSel, this.filters.series);
    this.loaded = true;
    void this.load(true);
  }

  private query(after: string): string {
    const p = new URLSearchParams();
    p.set('limit', String(PAGE));
    if (this.filters.status) p.set('status', this.filters.status);
    if (this.filters.app) p.set('app_id', this.filters.app);
    if (this.filters.series) p.set('series', this.filters.series);
    if (this.filters.q) p.set('q', this.filters.q);
    if (after) p.set('after', after);
    return `${ROUTES.posts}?${p.toString()}`;
  }

  private async load(reset: boolean): Promise<void> {
    const seq = ++this.seq;
    const err = q(this.root, '.fs-posts-error');
    setClass(this.more, 'is-busy', true);
    try {
      const out = await api.get<{ posts: Post[]; next: string }>(this.query(reset ? '' : this.next));
      if (seq !== this.seq) return;
      this.items = reset ? out.posts : [...this.items, ...out.posts.filter((p) => !this.items.some((x) => x.id === p.id))];
      this.next = out.next;
      setHidden(err, true);
      this.paint();
    } catch (e) {
      if (seq !== this.seq) return;
      setText(err, isStatus(e, 404) ? 'The post list is not available on this server yet.' : `The posts could not load. ${sentence(e)}`);
      setHidden(err, false);
      if (reset) { this.items = []; this.paint(); }
    } finally {
      if (seq === this.seq) setClass(this.more, 'is-busy', false);
    }
  }

  private paint(): void {
    patchList(this.rows, this.items, {
      key: (p) => p.id,
      create: (p) => { const n = this.row(); this.paintRow(n, p); return n; },
      update: (n, p) => this.paintRow(n, p),
    });
    setHidden(q(this.root, '.fs-posts-table .fs-empty'), this.items.length > 0);
    setHidden(this.more, !this.next);
    const f = this.filters;
    const n = this.items.length;
    const filtered = f.status || f.app || f.series || f.q;
    setText(q(this.root, '[data-k="sub"]'), n === 0 ? (filtered ? 'Nothing matches these filters.' : 'No posts yet.') : `${n}${this.next ? '+' : ''} ${n === 1 ? 'post' : 'posts'}${filtered ? ' match' : ''}, newest change first`);
  }

  private row(): HTMLElement {
    const n = el(`<a class="fs-table-row fs-posts-row"><span class="fs-posts-thumb"></span><span class="fs-cell fs-posts-title"><span class="fs-posts-title-text"></span><span class="fs-posts-title-sub"></span></span><span class="fs-cell"><span class="fs-badge"></span></span><span class="fs-cell fs-posts-chips"></span><span class="fs-cell fs-posts-chips" data-k="clips"></span><span class="fs-cell is-num" data-k="updated"></span></a>`);
    q(n, '.fs-posts-thumb').append(playerBox('is-thumb'));
    return n;
  }

  private paintRow(n: HTMLElement, p: Post): void {
    (n as HTMLAnchorElement).href = `#/posts/${encodeURIComponent(p.id)}`;
    const title = p.title || 'Untitled post';
    setText(q(n, '.fs-posts-title-text'), title);
    setTitle(n, title);
    setText(q(n, '.fs-posts-title-sub'), [this.appNames.get(p.app_id) ?? p.app_id, p.series].filter(Boolean).join(' · ') || 'No app or series');
    const badge = q(n, '.fs-badge');
    if (badge.dataset.st !== p.status) badge.dataset.st = p.status;
    setText(badge, STATUS_LABEL[p.status] ?? p.status);
    setText(q(n, '[data-k="updated"]'), ago(p.updated_at));
    setTitle(q(n, '[data-k="updated"]'), new Date(p.updated_at).toLocaleString());
    void postDetail(p.id, p.updated_at).then((d) => {
      if (!d || !n.isConnected) return;
      const clips = (d.assets ?? []).filter((a) => a.kind !== 'audio');
      const first = clips[0];
      paintPlayer(q(n, '.fs-posts-player'), first?.id ?? '', first ? ratio(first) : '4 / 5', first?.name ?? title, first?.kind ?? 'image');
      const plats = [...new Set((d.variants ?? []).map((v) => v.platform))];
      chips(n.querySelectorAll<HTMLElement>('.fs-posts-chips')[0] as HTMLElement, plats.map((x) => ({ k: x, t: PLATFORM_ICON[x] ?? x.toUpperCase(), title: `${(d.variants ?? []).filter((v) => v.platform === x).length} for ${x}` })), 'No variants');
      const sizes = [...new Set(clips.map(sizeLabel))];
      chips(q(n, '[data-k="clips"]'), sizes.map((s) => ({ k: s, t: s, title: `${clips.filter((c) => sizeLabel(c) === s).length} at ${s}` })), 'No clips');
    }).catch(() => undefined);
  }

  private async loadOptions(): Promise<void> {
    const [list, posts] = await Promise.all([apps(true), allPosts().catch(() => [] as Post[])]);
    this.appNames = new Map(list.map((a: App) => [a.id, a.name]));
    fillOptions(this.appSel, 'Every app', list.map((a) => ({ v: a.id, t: a.name })));
    const series = [...new Set(posts.map((p) => p.series).filter(Boolean))].sort();
    fillOptions(this.seriesSel, 'Every series', series.map((s) => ({ v: s, t: s })));
    setValue(this.appSel, this.filters.app);
    setValue(this.seriesSel, this.filters.series);
    for (const p of this.items) { const r = this.rows.querySelector<HTMLElement>(`[data-key="${CSS.escape(p.id)}"]`); if (r) setText(q(r, '.fs-posts-title-sub'), [this.appNames.get(p.app_id) ?? p.app_id, p.series].filter(Boolean).join(' · ') || 'No app or series'); }
  }

  async refreshPost(id: string, deleted: boolean): Promise<void> {
    if (!this.loaded) return;
    if (!this.visible) { this.dirty = true; return; }
    if (deleted) { this.items = this.items.filter((p) => p.id !== id); this.paint(); return; }
    const p = await postDetail(id, Date.now()).catch(() => null);
    if (!p) { this.items = this.items.filter((x) => x.id !== id); this.paint(); return; }
    const f = this.filters;
    const lc = f.q.toLowerCase();
    const fits = (!f.status || p.status === f.status) && (!f.app || p.app_id === f.app) && (!f.series || p.series === f.series) && (!lc || p.title.toLowerCase().includes(lc) || p.caption.toLowerCase().includes(lc));
    const rest = this.items.filter((x) => x.id !== id);
    this.items = fits ? [p, ...rest].sort((a, b) => b.updated_at - a.updated_at || (b.id < a.id ? -1 : 1)) : rest;
    this.paint();
  }
}

export function fillOptions(sel: HTMLSelectElement, none: string | null, opts: Array<{ v: string; t: string }>): void {
  const want = [...(none !== null ? [{ v: '', t: none }] : []), ...opts];
  const have = Array.from(sel.options);
  if (have.length === want.length && have.every((o, i) => o.value === want[i]?.v && o.textContent === want[i]?.t)) return;
  const keep = sel.value;
  sel.replaceChildren(...want.map((o) => { const x = document.createElement('option'); x.value = o.v; x.textContent = o.t; return x; }));
  sel.value = want.some((o) => o.v === keep) ? keep : (want[0]?.v ?? '');
}

export function chips(host: HTMLElement, items: Array<{ k: string; t: string; title: string }>, none: string): void {
  const list = items.length ? items : [{ k: '__none', t: none, title: none }];
  patchList(host, list, {
    key: (x) => x.k,
    create: (x) => { const c = el(`<span class="fs-format${x.k === '__none' ? ' is-none' : ''}"></span>`); setText(c, x.t); setTitle(c, x.title); return c; },
    update: (c, x) => { setText(c, x.t); setTitle(c, x.title); },
  });
}
