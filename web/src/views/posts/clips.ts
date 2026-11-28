import { api } from '../../api/client';
import { ROUTES, type Asset } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { el, patchList, q, setClass, setHidden, setStyleVar, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ViewContext } from '../../ui/frame/api';
import { dropZone, paintPlayer, playerBox, upload } from './media';
import { emptyHtml, ratio, secs, sentence, sizeLabel } from './shared';

interface Pending { key: string; name: string; share: number; error: string }
type Item = { a: Asset; p?: undefined } | { a?: undefined; p: Pending };

let upSeq = 0;

export class ClipStrip {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly input: HTMLInputElement;
  private assets: Asset[] = [];
  private pending: Pending[] = [];
  private picker: Picker | null = null;
  postId = '';
  onChange: () => void = () => undefined;

  constructor(private readonly ctx: ViewContext) {
    this.root = el(`<section class="fs-section fs-posts-clips" aria-label="Clips">
  <div class="fs-section-head"><h2 class="fs-section-title">Clips</h2><span class="fs-badge is-count" data-k="n">0</span>
    <div class="fs-section-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="attach">${icon('folder', 14)}From the library</button><button class="fs-btn fs-btn-sm" type="button" data-act="upload">${icon('upload', 14)}Upload</button><input type="file" accept="video/*,image/*" multiple hidden></div></div>
  <div class="fs-posts-strip-zone">
    <div class="fs-posts-strip"></div>
    ${emptyHtml('film', 'No clips yet', 'Drop video or picture files here, or pick them from the media library.')}
  </div>
</section>`);
    this.list = q(this.root, '.fs-posts-strip');
    this.input = q<HTMLInputElement>(this.root, 'input[type="file"]');
    q(this.root, '[data-act="upload"]').addEventListener('click', () => this.input.click());
    q(this.root, '[data-act="attach"]').addEventListener('click', () => this.openPicker());
    this.input.addEventListener('change', () => { const files = Array.from(this.input.files ?? []); this.input.value = ''; if (files.length) void this.uploadFiles(files); });
    dropZone(q(this.root, '.fs-posts-strip-zone'), (files) => void this.uploadFiles(files));
    this.list.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const card = t.closest<HTMLElement>('.fs-posts-clip');
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (!card?.dataset.key) return;
      if (act === 'detach') void this.detach(card.dataset.key);
      if (act === 'dismiss') { this.pending = this.pending.filter((p) => p.key !== card.dataset.key); this.paint(); }
    });
  }

  set(assets: Asset[]): void { this.assets = assets.filter((a) => a.kind !== 'audio'); this.paint(); this.picker?.mark(new Set(this.assets.map((a) => a.id))); }

  private paint(): void {
    const items: Item[] = [...this.assets.map((a) => ({ a })), ...this.pending.map((p) => ({ p }))];
    patchList(this.list, items, {
      key: (x) => (x.a ? x.a.id : x.p.key),
      create: (x) => { const n = x.a ? this.card() : this.pendingCard(); this.paintItem(n, x); return n; },
      update: (n, x) => this.paintItem(n, x),
    });
    setText(q(this.root, '[data-k="n"]'), String(this.assets.length));
    setHidden(q(this.root, '.fs-posts-strip-zone > .fs-empty'), items.length > 0);
  }

  private card(): HTMLElement {
    const n = el(`<figure class="fs-posts-clip"><figcaption class="fs-posts-clip-meta"><span class="fs-posts-clip-name"></span><span class="fs-posts-clip-facts"><span class="fs-format" data-k="size"></span><span class="fs-mono" data-k="dur"></span><button class="fs-icon-btn is-sm" type="button" data-act="detach" aria-label="Take this clip off the post">${icon('close', 14)}</button></span></figcaption></figure>`);
    n.prepend(playerBox());
    return n;
  }

  private pendingCard(): HTMLElement {
    return el(`<figure class="fs-posts-clip is-pending"><div class="fs-posts-player"><span class="fs-posts-player-none">${icon('upload', 20)}</span></div><figcaption class="fs-posts-clip-meta"><span class="fs-posts-clip-name"></span><div class="fs-meter"><span></span></div><span class="fs-note" data-k="state"></span><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="dismiss" hidden>Dismiss</button></figcaption></figure>`);
  }

  private paintItem(n: HTMLElement, x: Item): void {
    if (x.a) {
      const a = x.a;
      paintPlayer(q(n, '.fs-posts-player'), a.id, ratio(a), a.name, a.kind);
      setText(q(n, '.fs-posts-clip-name'), a.name);
      setTitle(q(n, '.fs-posts-clip-name'), `${a.name} · ${a.width}x${a.height}`);
      setText(q(n, '[data-k="size"]'), sizeLabel(a));
      setText(q(n, '[data-k="dur"]'), a.kind === 'video' ? secs(a.duration_ms) : 'Still');
      return;
    }
    const p = x.p;
    setStyleVar(q(n, '.fs-posts-player'), '--fs-posts-ratio', '4 / 5');
    setText(q(n, '.fs-posts-clip-name'), p.name);
    setStyleVar(q(n, '.fs-meter'), '--fs-meter', `${Math.round(p.share * 100)}%`);
    setClass(q(n, '.fs-meter'), 'is-bad', !!p.error);
    setText(q(n, '[data-k="state"]'), p.error || (p.share >= 1 ? 'Reading the file' : `Uploading ${Math.round(p.share * 100)}%`));
    setClass(q(n, '[data-k="state"]'), 'is-error', !!p.error);
    setHidden(q(n, '[data-act="dismiss"]'), !p.error);
  }

  async uploadFiles(files: File[]): Promise<void> {
    const postId = this.postId;
    await Promise.all(files.map(async (f) => {
      const p: Pending = { key: `up:${++upSeq}`, name: f.name, share: 0, error: '' };
      this.pending.push(p);
      this.paint();
      try {
        const out = await upload(f, (s) => { p.share = s; this.paint(); });
        if (out.warning) this.ctx.toast(out.warning);
        await this.attachTo(postId, out.asset.id);
        this.pending = this.pending.filter((x) => x !== p);
        this.paint();
      } catch (e) {
        p.error = e instanceof Error ? e.message : sentence(e);
        this.paint();
      }
    }));
  }

  async attachTo(postId: string, assetId: string): Promise<void> {
    const out = await api.post<{ assets: Asset[] }>(`${ROUTES.posts}/${encodeURIComponent(postId)}/assets`, { asset_id: assetId, role: 'clip' });
    if (postId === this.postId) { this.set(out.assets); this.onChange(); }
  }

  private async detach(assetId: string): Promise<void> {
    const a = this.assets.find((x) => x.id === assetId);
    if (!a) return;
    const ok = await this.ctx.confirm('Take this clip off the post?', `${a.name} stays in the media library, so you can attach it again later.`, 'Take it off');
    if (!ok) return;
    try {
      await api.del(`${ROUTES.posts}/${encodeURIComponent(this.postId)}/assets/${encodeURIComponent(assetId)}`);
      this.set(this.assets.filter((x) => x.id !== assetId));
      this.onChange();
    } catch (e) { this.ctx.toast(`The clip is still attached. ${sentence(e)}`, 'error'); }
  }

  private openPicker(): void {
    this.picker ??= new Picker(this.ctx, (id) => this.attachTo(this.postId, id));
    this.picker.show(new Set(this.assets.map((a) => a.id)));
  }
}

class Picker extends Dialog {
  private readonly grid: HTMLElement;
  private readonly more: HTMLButtonElement;
  private readonly note: HTMLElement;
  private kind: 'video' | 'image' = 'video';
  private items: Asset[] = [];
  private next = '';
  private attached = new Set<string>();
  private seq = 0;

  constructor(private readonly ctx: ViewContext, private readonly attach: (id: string) => Promise<void>) {
    super('Attach from the media library', 760);
    this.body.append(el(`<div class="fs-seg is-quiet fs-posts-pick-kind" role="group" aria-label="Kind"><button type="button" aria-pressed="true" data-kind="video">Videos</button><button type="button" aria-pressed="false" data-kind="image">Pictures</button></div>`));
    this.note = el('<p class="fs-note" role="status">&nbsp;</p>');
    this.grid = el('<div class="fs-card-grid fs-posts-pick"></div>');
    this.more = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-posts-pick-more" type="button" hidden>Load more</button>');
    this.body.append(this.note, this.grid, this.more);
    this.button('Done', 'primary', () => this.close());
    this.body.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const k = t.closest<HTMLButtonElement>('[data-kind]');
      if (k?.dataset.kind) { this.kind = k.dataset.kind as 'video' | 'image'; for (const b of Array.from(this.body.querySelectorAll('[data-kind]'))) b.setAttribute('aria-pressed', String(b === k)); void this.load(true); return; }
      const card = t.closest<HTMLButtonElement>('.fs-card');
      if (card?.dataset.key && !card.disabled) void this.pick(card);
    });
    this.more.addEventListener('click', () => void this.load(false));
  }

  show(attached: Set<string>): void {
    this.attached = attached;
    this.open(this.body.querySelector<HTMLElement>('[aria-pressed="true"]'));
    void this.load(true);
  }

  mark(attached: Set<string>): void { this.attached = attached; this.paint(); }

  private async load(reset: boolean): Promise<void> {
    const seq = ++this.seq;
    try {
      const out = await api.get<{ assets: Asset[]; next: string }>(`${ROUTES.media}?kind=${this.kind}&limit=48${!reset && this.next ? `&after=${encodeURIComponent(this.next)}` : ''}`);
      if (seq !== this.seq) return;
      this.items = reset ? out.assets : [...this.items, ...out.assets];
      this.next = out.next;
      setText(this.note, this.items.length ? 'Pick the clips this post uses. Each one is attached right away.' : this.kind === 'video' ? 'No videos in the library yet. Upload one from the post.' : 'No pictures in the library yet.');
      setClass(this.note, 'is-error', false);
    } catch (e) {
      if (seq !== this.seq) return;
      setText(this.note, `The media library could not load. ${sentence(e)}`);
      setClass(this.note, 'is-error', true);
      if (reset) this.items = [];
    }
    this.paint();
  }

  private paint(): void {
    patchList(this.grid, this.items, {
      key: (a) => a.id,
      create: (a) => {
        const n = el<HTMLButtonElement>(`<button class="fs-card" type="button"><span class="fs-card-preview"><img alt="" loading="lazy" decoding="async"><span class="fs-badge" data-st="ready" hidden>Attached</span></span><span class="fs-card-body"><span class="fs-card-name"></span><span class="fs-card-meta"></span></span></button>`);
        const img = q<HTMLImageElement>(n, 'img');
        img.addEventListener('error', () => { img.hidden = true; });
        img.src = `${ROUTES.media}/${encodeURIComponent(a.id)}/poster`;
        this.paintCard(n, a);
        return n;
      },
      update: (n, a) => this.paintCard(n, a),
    });
    setHidden(this.more, !this.next);
  }

  private paintCard(n: HTMLElement, a: Asset): void {
    const on = this.attached.has(a.id);
    setText(q(n, '.fs-card-name'), a.name);
    setTitle(n, a.name);
    setText(q(n, '.fs-card-meta'), [sizeLabel(a), a.kind === 'video' ? secs(a.duration_ms) : `${a.width}x${a.height}`].join(' · '));
    setHidden(q(n, '.fs-badge'), !on);
    (n as HTMLButtonElement).disabled = on;
    setClass(n, 'is-selected', on);
  }

  private async pick(card: HTMLButtonElement): Promise<void> {
    const id = card.dataset.key ?? '';
    card.disabled = true;
    try { await this.attach(id); } catch (e) { card.disabled = false; this.ctx.toast(`That clip could not be attached. ${sentence(e)}`, 'error'); }
  }
}
