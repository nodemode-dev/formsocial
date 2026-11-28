import type { ViewContext } from '../../ui/frame/api';
import { el, escapeHtml, patchList, q, setChecked, setClass, setDisabled, setHidden, setText, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { ago, copyText, errText, hooksApi, type Delivery, type HookIn, type HookOut } from './data';
import { dialogs } from './dialogs';
import { catalog, loadCatalog, setHooks } from './store';

const DELIVERY_BADGE: Record<string, string> = { queued: 'queued', delivered: 'done', failed: 'failed', received: 'done', refused: 'changes' };
const DELIVERY_WORD: Record<string, string> = { queued: 'Waiting to send', delivered: 'Delivered', failed: 'Failed', received: 'Received', refused: 'Refused' };

export interface HookEventData { what: string; id?: string; hook?: HookOut | HookIn; delivery?: Delivery; note?: string }

function paintDeliveries(list: HTMLElement, items: Delivery[], outbound: boolean, owner: boolean): void {
  patchList(list, items, {
    key: (d) => d.id,
    create: () => el(`<div class="fs-row fs-graph-drow"><span class="fs-row-main"><span class="fs-row-title"><span class="fs-mono" data-k="event"></span></span><span class="fs-row-sub" data-k="sub"></span><span class="fs-row-sub fs-graph-err" data-k="err"></span></span><span class="fs-row-meta"><span class="fs-badge"></span>${outbound ? `<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="redeliver">${icon('refresh', 14)}Redeliver</button>` : ''}</span></div>`),
    update: () => undefined,
  });
  for (const n of Array.from(list.children) as HTMLElement[]) {
    const d = items.find((x) => x.id === n.dataset.key);
    if (!d) continue;
    setText(q(n, '[data-k="event"]'), d.event || 'no event name');
    const bits = [ago(d.created_at)];
    if (outbound) bits.push(`${d.attempts} ${d.attempts === 1 ? 'try' : 'tries'}`);
    if (d.status_code) bits.push(`status ${d.status_code}`);
    if (outbound && d.state === 'queued' && d.next_at > Date.now()) bits.push(`next try ${new Date(d.next_at).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}`);
    setText(q(n, '[data-k="sub"]'), bits.join(' · '));
    const err = q(n, '[data-k="err"]');
    setText(err, d.error);
    setHidden(err, !d.error);
    const b = q(n, '.fs-badge');
    const st = DELIVERY_BADGE[d.state] ?? 'draft';
    if (b.dataset.st !== st) b.dataset.st = st;
    setText(b, DELIVERY_WORD[d.state] ?? d.state);
    const re = n.querySelector<HTMLButtonElement>('[data-act="redeliver"]');
    if (re) setDisabled(re, !owner || d.state === 'queued');
  }
}

function upsert<T extends { id: string }>(list: T[], item: T, front = false): T[] {
  const i = list.findIndex((x) => x.id === item.id);
  if (i >= 0) { const out = [...list]; out[i] = item; return out; }
  return front ? [item, ...list] : [...list, item];
}

abstract class HookPane<T extends HookOut | HookIn> {
  readonly root: HTMLElement;
  protected hooks: T[] = [];
  protected deliveries: Delivery[] = [];
  protected selected = '';
  protected readonly list: HTMLElement;
  protected readonly detail: HTMLElement;
  protected readonly empty: HTMLElement;
  protected readonly msg: HTMLElement;
  protected readonly owner: boolean;
  private dseq = 0;

  constructor(protected readonly ctx: ViewContext, title: string, newLabel: string, emptyText: string, detailHtml: string) {
    this.owner = ctx.user.role === 'owner';
    this.root = el(`<section class="fs-panel fs-graph-hookpane">
  <div class="fs-panel-head"><span class="fs-panel-title">${escapeHtml(title)}</span><span class="fs-panel-count"></span><div class="fs-panel-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="new">${icon('plus', 14)}${escapeHtml(newLabel)}</button></div></div>
  <p class="fs-note is-error fs-graph-pad" data-k="msg" hidden></p>
  <div class="fs-list fs-graph-hooklist"></div>
  <div class="fs-empty is-compact" data-k="empty"><span class="fs-empty-title">None yet</span><span class="fs-empty-note">${escapeHtml(emptyText)}</span></div>
  <div class="fs-graph-hookdetail" hidden>${detailHtml}
    <div class="fs-graph-sub">Deliveries</div>
    <div class="fs-list fs-graph-dlist"></div>
    <p class="fs-note" data-k="dnone">Nothing yet.</p>
  </div>
</section>`);
    this.list = q(this.root, '.fs-graph-hooklist');
    this.detail = q(this.root, '.fs-graph-hookdetail');
    this.empty = q(this.root, '[data-k="empty"]');
    this.msg = q(this.root, '[data-k="msg"]');
    setDisabled(q<HTMLButtonElement>(this.root, '[data-act="new"]'), !this.owner);
    this.list.addEventListener('click', (e) => {
      if ((e.target as HTMLElement).closest('.fs-switch')) return;
      const id = (e.target as HTMLElement).closest<HTMLElement>('.fs-row')?.dataset.key;
      if (id) this.pick(id);
    });
    this.list.addEventListener('keydown', (e) => {
      const row = (e.target as HTMLElement).closest<HTMLElement>('.fs-row');
      if ((e.key === 'Enter' || e.key === ' ') && row && row === e.target && row.dataset.key) { e.preventDefault(); this.pick(row.dataset.key); }
    });
    this.list.addEventListener('change', (e) => {
      const t = e.target as HTMLInputElement;
      const id = t.closest<HTMLElement>('.fs-row')?.dataset.key;
      if (id && t.classList.contains('fs-switch')) void this.patch(id, { enabled: t.checked }, t.checked ? 'Hook turned on.' : 'Hook turned off.');
    });
    q(this.root, '.fs-graph-dlist').addEventListener('click', (e) => {
      const id = (e.target as HTMLElement).closest<HTMLElement>('[data-act="redeliver"]')?.closest<HTMLElement>('.fs-row')?.dataset.key;
      if (id) void this.redeliver(id);
    });
  }

  protected abstract fetch(): Promise<T[]>;
  protected abstract fetchDeliveries(id: string): Promise<Delivery[]>;
  protected abstract patchApi(id: string, body: Record<string, unknown>): Promise<T>;
  protected abstract rowSub(h: T): string;
  protected abstract paintDetail(h: T): void;
  protected abstract publish(): void;

  async load(): Promise<void> {
    try {
      this.hooks = await this.fetch();
      setHidden(this.msg, true);
      if (!this.hooks.some((h) => h.id === this.selected)) this.selected = this.hooks[0]?.id ?? '';
      this.paint();
      if (this.selected) void this.loadDeliveries();
    } catch (e) { setText(this.msg, errText(e, 'The hooks could not be read. Reload to try again.')); setHidden(this.msg, false); }
  }

  protected pick(id: string): void {
    if (this.selected === id) return;
    this.selected = id;
    this.deliveries = [];
    this.paint();
    void this.loadDeliveries();
  }

  protected async loadDeliveries(): Promise<void> {
    const id = this.selected;
    const seq = ++this.dseq;
    try {
      const list = await this.fetchDeliveries(id);
      if (seq !== this.dseq || id !== this.selected) return;
      this.deliveries = list;
      this.paintDeliveryList();
    } catch (e) { if (seq === this.dseq) { setText(this.msg, errText(e, 'The deliveries could not be read.')); setHidden(this.msg, false); } }
  }

  protected paintDeliveryList(): void {
    paintDeliveries(q(this.root, '.fs-graph-dlist'), this.deliveries, this instanceof OutPane, this.owner);
    setHidden(q(this.root, '[data-k="dnone"]'), this.deliveries.length > 0);
  }

  onEvent(d: HookEventData, mine: 'out' | 'in'): void {
    if (d.what === mine && d.hook) { this.hooks = upsert(this.hooks, d.hook as T); if (!this.selected) this.selected = d.hook.id; this.paint(); if (d.note) this.ctx.toast(d.note, 'error'); }
    if (d.what === `${mine}_deleted` && d.id) { this.hooks = this.hooks.filter((h) => h.id !== d.id); if (this.selected === d.id) this.selected = this.hooks[0]?.id ?? ''; this.paint(); }
    if (d.what === 'delivery' && d.delivery && d.delivery.hook_id === this.selected && (d.delivery.direction === mine || !d.delivery.direction)) {
      const keep = this.deliveries.find((x) => x.id === d.delivery?.id);
      this.deliveries = upsert(this.deliveries, { ...d.delivery, payload: keep?.payload ?? '' }, true).slice(0, 30);
      this.paintDeliveryList();
    }
  }

  protected current(): T | undefined { return this.hooks.find((h) => h.id === this.selected); }

  protected paint(): void {
    setText(q(this.root, '.fs-panel-count'), String(this.hooks.length));
    patchList(this.list, this.hooks, {
      key: (h) => h.id,
      create: () => el('<div class="fs-row" tabindex="0" role="button"><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-badge" data-k="fail" data-st="failed"></span><input class="fs-switch" type="checkbox"></span></div>'),
      update: () => undefined,
    });
    for (const n of Array.from(this.list.children) as HTMLElement[]) {
      const h = this.hooks.find((x) => x.id === n.dataset.key);
      if (!h) continue;
      setText(q(n, '.fs-row-title'), h.name);
      setText(q(n, '.fs-row-sub'), this.rowSub(h));
      const fails = 'failures' in h ? h.failures : 0;
      const f = q(n, '[data-k="fail"]');
      setText(f, `${fails} failed`);
      setHidden(f, !fails);
      const sw = q<HTMLInputElement>(n, '.fs-switch');
      setChecked(sw, h.enabled);
      setDisabled(sw, !this.owner);
      sw.setAttribute('aria-label', `${h.name} is ${h.enabled ? 'on' : 'off'}`);
      setClass(n, 'is-selected', h.id === this.selected);
    }
    setHidden(this.empty, this.hooks.length > 0);
    const h = this.current();
    setHidden(this.detail, !h);
    if (h) this.paintDetail(h);
    for (const b of Array.from(this.detail.querySelectorAll<HTMLButtonElement | HTMLInputElement>('button[data-own], input[data-own]'))) setDisabled(b, !this.owner);
  }

  protected async patch(id: string, body: Record<string, unknown>, ok: string): Promise<void> {
    try { const h = await this.patchApi(id, body); this.hooks = upsert(this.hooks, h); this.publish(); this.ctx.toast(ok); } catch (e) { this.ctx.toast(errText(e), 'error'); }
    this.paint();
  }

  private async redeliver(id: string): Promise<void> {
    try { const d = await hooksApi.redeliver(id); this.deliveries = upsert(this.deliveries, d, true); this.paintDeliveryList(); this.ctx.toast('Queued to send again.'); } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  protected async secret(set: (body: Record<string, unknown>) => Promise<{ secret?: string }>, generate: boolean): Promise<void> {
    let body: Record<string, unknown>;
    if (generate) {
      if (!await this.ctx.confirm('Make a new secret?', 'The old secret stops working at once. The other side must get the new one before it can check calls again.', 'Make a new secret')) return;
      body = { generate: true };
    } else {
      const v = await this.ctx.prompt('Set the secret', '', { label: 'Secret', type: 'password', okLabel: 'Save', note: 'At least 16 characters. It is kept sealed and never shown again.' });
      if (!v) return;
      body = { value: v };
    }
    try {
      const out = await set(body);
      await this.load();
      this.publish();
      if (out.secret) dialogs.secret().show('Your new secret', out.secret); else this.ctx.toast('Secret saved.');
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }
}

export class OutPane extends HookPane<HookOut> {
  private readonly nameIn: HTMLInputElement;
  private readonly urlIn: HTMLInputElement;
  private readonly chips: HTMLElement;
  private readonly saveBtn: HTMLButtonElement;
  private picked: string[] = [];
  private editing = '';

  constructor(ctx: ViewContext) {
    super(ctx, 'Outgoing webhooks', 'New webhook', 'An outgoing webhook tells another system when something happens here, such as a post being published.', `
    <label class="fs-field is-stack"><span>Name</span><input class="fs-input" type="text" maxlength="80" data-k="name" data-own></label>
    <label class="fs-field is-stack"><span>Address</span><input class="fs-input is-mono" type="url" spellcheck="false" data-k="url" data-own></label>
    <div class="fs-graph-sub">Events it gets</div>
    <div class="fs-graph-chips fs-graph-evchips" role="group" aria-label="Events"></div>
    <div class="fs-graph-inline"><button class="fs-btn fs-btn-sm" type="button" data-act="save" data-own>Save changes</button><span class="fs-note" data-k="secret"></span></div>
    <div class="fs-graph-actions">
      <button class="fs-btn fs-btn-sm" type="button" data-act="test" data-own>${icon('send', 14)}Send a test</button>
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="gen" data-own>${icon('key', 14)}Make a new secret</button>
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="set" data-own>Set the secret...</button>
      <button class="fs-btn fs-btn-sm fs-btn-danger" type="button" data-act="del" data-own>Delete</button>
    </div>`);
    this.nameIn = q<HTMLInputElement>(this.detail, '[data-k="name"]');
    this.urlIn = q<HTMLInputElement>(this.detail, '[data-k="url"]');
    this.chips = q(this.detail, '.fs-graph-evchips');
    this.saveBtn = q<HTMLButtonElement>(this.detail, '[data-act="save"]');
    const dirty = (): void => this.paintSave();
    this.nameIn.addEventListener('input', dirty);
    this.urlIn.addEventListener('input', dirty);
    this.chips.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const info = t.closest<HTMLElement>('[data-info]')?.dataset.info;
      if (info) { dialogs.event().show(info); return; }
      const ev = t.closest<HTMLElement>('[data-ev]')?.dataset.ev;
      if (!ev || !this.owner) return;
      if (this.picked.includes(ev)) this.picked = this.picked.filter((x) => x !== ev);
      else this.picked = ev === '*' ? ['*'] : [...this.picked.filter((x) => x !== '*'), ev];
      this.paintChips();
      this.paintSave();
    });
    this.root.addEventListener('click', (e) => {
      const a = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act;
      const h = this.current();
      if (a === 'new') this.create();
      if (!h) return;
      if (a === 'save') void this.patch(h.id, { name: this.nameIn.value.trim(), url: this.urlIn.value.trim(), events: this.picked }, 'Webhook saved.').then(() => { this.editing = ''; this.paint(); });
      if (a === 'test') void this.test(h);
      if (a === 'gen') void this.secret((b) => hooksApi.outSecret(h.id, b), true);
      if (a === 'set') void this.secret((b) => hooksApi.outSecret(h.id, b), false);
      if (a === 'del') void this.ctx.confirm('Delete this webhook?', `"${h.name}" and its deliveries are deleted. Recipes that send to it will fail until you pick another one.`, 'Delete', true).then(async (ok) => {
        if (!ok) return;
        try { await hooksApi.outDelete(h.id); this.hooks = this.hooks.filter((x) => x.id !== h.id); this.selected = this.hooks[0]?.id ?? ''; this.publish(); this.paint(); if (this.selected) void this.loadDeliveries(); this.ctx.toast('Webhook deleted.'); } catch (err) { this.ctx.toast(errText(err), 'error'); }
      });
    });
  }

  protected fetch(): Promise<HookOut[]> { return hooksApi.outList(); }
  protected fetchDeliveries(id: string): Promise<Delivery[]> { return hooksApi.outDeliveries(id); }
  protected patchApi(id: string, body: Record<string, unknown>): Promise<HookOut> { return hooksApi.outPatch(id, body); }
  protected publish(): void { setHooks(this.hooks, null); }
  protected rowSub(h: HookOut): string { return `${h.url} · ${h.events.includes('*') ? 'every event' : `${h.events.length} event${h.events.length === 1 ? '' : 's'}`}`; }

  protected paintDetail(h: HookOut): void {
    if (this.editing !== h.id) { this.editing = h.id; this.nameIn.value = h.name; this.urlIn.value = h.url; this.picked = [...h.events]; }
    this.nameIn.readOnly = !this.owner;
    this.urlIn.readOnly = !this.owner;
    setText(q(this.detail, '[data-k="secret"]'), `${h.secret_set ? 'Signed with a secret.' : 'No secret set.'}${h.failures ? ` ${h.failures} deliveries gave up in a row.` : ''}`);
    this.paintChips();
    this.paintSave();
  }

  private paintChips(): void {
    const all: Array<[string, string]> = [['*', 'Every event'], ...catalog.events.map((e): [string, string] => [e.name, e.name])];
    patchList(this.chips, all, {
      key: (x) => x[0],
      create: (x) => el(`<span class="fs-graph-evchip"><button class="fs-chip" type="button" aria-pressed="false" data-ev="${escapeHtml(x[0])}">${escapeHtml(x[1])}</button><button class="fs-icon-btn is-sm" type="button" data-info="${escapeHtml(x[0])}" aria-label="About ${escapeHtml(x[1])}" title="What this event sends">${icon('info', 14)}</button></span>`),
      update: () => undefined,
    });
    for (const n of Array.from(this.chips.children) as HTMLElement[]) {
      const b = q<HTMLButtonElement>(n, '[data-ev]');
      const on = this.picked.includes(n.dataset.key ?? '');
      if (b.getAttribute('aria-pressed') !== String(on)) b.setAttribute('aria-pressed', String(on));
      b.title = catalog.events.find((e) => e.name === n.dataset.key)?.help ?? 'Every event, including ones added later';
      setDisabled(b, !this.owner);
    }
  }

  private paintSave(): void {
    const h = this.current();
    const changed = !!h && (this.nameIn.value.trim() !== h.name || this.urlIn.value.trim() !== h.url || this.picked.slice().sort().join(',') !== h.events.slice().sort().join(','));
    setDisabled(this.saveBtn, !this.owner || !changed || this.picked.length === 0);
  }

  private create(): void {
    dialogs.hook().ask(true, async (v) => {
      try {
        const out = await hooksApi.outCreate({ name: v.name, url: v.url, events: v.events, enabled: true });
        this.hooks = upsert(this.hooks, out.hook);
        this.selected = out.hook.id;
        this.deliveries = [];
        this.publish();
        this.paint();
        this.paintDeliveryList();
        dialogs.secret().show('Webhook made. Here is its secret', out.secret);
        return '';
      } catch (e) { return errText(e); }
    });
  }

  private async test(h: HookOut): Promise<void> {
    const b = q<HTMLButtonElement>(this.detail, '[data-act="test"]');
    setDisabled(b, true);
    try {
      const d = await hooksApi.outTest(h.id);
      this.deliveries = upsert(this.deliveries, d, true);
      this.paintDeliveryList();
      if (d.state === 'delivered') this.ctx.toast(`Test delivered${d.status_code ? ` (status ${d.status_code})` : ''}.`);
      else this.ctx.toast(`The test was not delivered. ${d.error || 'The other side did not answer with a 2xx status.'}`, 'error');
    } catch (e) { this.ctx.toast(errText(e), 'error'); } finally { setDisabled(b, !this.owner); }
  }
}

export class InPane extends HookPane<HookIn> {
  private readonly nameIn: HTMLInputElement;
  private readonly kind: HTMLElement;

  constructor(ctx: ViewContext) {
    super(ctx, 'Incoming hooks', 'New incoming hook', 'An incoming hook gives another system, such as GitHub, an address to call. Recipes can start or carry on when it is called.', `
    <label class="fs-field is-stack"><span>Name</span><input class="fs-input" type="text" maxlength="80" data-k="name" data-own></label>
    <div class="fs-field is-stack"><span>Who calls it</span><div class="fs-seg is-quiet" role="group" aria-label="Kind"><button type="button" data-kind="generic" data-own>Generic</button><button type="button" data-kind="github" data-own>GitHub</button></div></div>
    <div class="fs-field is-stack"><span>Address to paste into the sender</span><div class="fs-graph-inline"><code class="fs-graph-code fs-mono" data-k="url"></code><button class="fs-btn fs-btn-sm" type="button" data-act="copy">${icon('copy', 14)}Copy</button></div></div>
    <p class="fs-note" data-k="secret"></p>
    <div class="fs-graph-actions">
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="gen" data-own>${icon('key', 14)}Make a new secret</button>
      <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="set" data-own>Set the secret...</button>
      <button class="fs-btn fs-btn-sm fs-btn-danger" type="button" data-act="del" data-own>Delete</button>
    </div>`);
    this.nameIn = q<HTMLInputElement>(this.detail, '[data-k="name"]');
    this.kind = q(this.detail, '.fs-seg');
    this.nameIn.addEventListener('change', () => { const h = this.current(); const v = this.nameIn.value.trim(); if (h && v && v !== h.name) void this.patch(h.id, { name: v }, 'Name saved.'); });
    this.kind.addEventListener('click', (e) => { const k = (e.target as HTMLElement).closest<HTMLElement>('[data-kind]')?.dataset.kind; const h = this.current(); if (h && k && k !== h.kind) void this.patch(h.id, { kind: k }, `Now checks ${k === 'github' ? 'GitHub' : 'FormSocial'} signatures.`); });
    this.root.addEventListener('click', (e) => {
      const a = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act;
      const h = this.current();
      if (a === 'new') this.create();
      if (!h) return;
      if (a === 'copy') void copyText(h.url).then((ok) => this.ctx.toast(ok ? 'Address copied.' : 'The address could not be copied. Select it and copy by hand.', ok ? 'info' : 'error'));
      if (a === 'gen') void this.secret((b) => hooksApi.inSecret(h.id, b), true);
      if (a === 'set') void this.secret((b) => hooksApi.inSecret(h.id, b), false);
      if (a === 'del') void this.ctx.confirm('Delete this incoming hook?', `"${h.name}" stops taking calls at once. Recipes waiting for it will give up when their time runs out.`, 'Delete', true).then(async (ok) => {
        if (!ok) return;
        try { await hooksApi.inDelete(h.id); this.hooks = this.hooks.filter((x) => x.id !== h.id); this.selected = this.hooks[0]?.id ?? ''; this.publish(); this.paint(); if (this.selected) void this.loadDeliveries(); this.ctx.toast('Incoming hook deleted.'); } catch (err) { this.ctx.toast(errText(err), 'error'); }
      });
    });
  }

  protected fetch(): Promise<HookIn[]> { return hooksApi.inList(); }
  protected fetchDeliveries(id: string): Promise<Delivery[]> { return hooksApi.inDeliveries(id); }
  protected patchApi(id: string, body: Record<string, unknown>): Promise<HookIn> { return hooksApi.inPatch(id, body); }
  protected publish(): void { setHooks(null, this.hooks); }
  protected rowSub(h: HookIn): string { return `${h.kind === 'github' ? 'GitHub' : 'Generic'} · ${h.last_seen_at ? `last call ${ago(h.last_seen_at)}` : 'never called'}`; }

  protected paintDetail(h: HookIn): void {
    setValue(this.nameIn, h.name);
    this.nameIn.readOnly = !this.owner;
    for (const b of Array.from(this.kind.children) as HTMLElement[]) b.setAttribute('aria-pressed', String(b.dataset.kind === h.kind));
    setText(q(this.detail, '[data-k="url"]'), h.url);
    setText(q(this.detail, '[data-k="secret"]'), h.secret_set ? (h.kind === 'github' ? 'Put the same secret in the GitHub webhook settings, with content type application/json.' : 'Calls must be signed with the secret, as the note below explains.') : 'No secret set, so every call is refused. Make one first.');
  }

  private create(): void {
    dialogs.hook().ask(false, async (v) => {
      try {
        const out = await hooksApi.inCreate({ name: v.name, kind: v.kind, enabled: true });
        this.hooks = upsert(this.hooks, out.hook);
        this.selected = out.hook.id;
        this.deliveries = [];
        this.publish();
        this.paint();
        this.paintDeliveryList();
        dialogs.secret().show('Incoming hook made. Here is its secret', out.secret);
        return '';
      } catch (e) { return errText(e); }
    });
  }
}

export class HooksTab {
  readonly root: HTMLElement;
  private readonly out: OutPane;
  private readonly inb: InPane;
  private loaded = false;

  constructor(ctx: ViewContext) {
    this.out = new OutPane(ctx);
    this.inb = new InPane(ctx);
    this.root = el(`<div class="fs-graph-hooks" hidden>
  <div class="fs-graph-hookgrid"></div>
  <section class="fs-panel fs-graph-verify">
    <div class="fs-panel-head"><span class="fs-panel-title">How to verify our signature</span></div>
    <div class="fs-graph-pad">
      <p class="fs-note">Every call FormSocial sends carries this header:</p>
      <pre class="fs-graph-log fs-mono">X-FormSocial-Signature: t=&lt;unix seconds&gt;,v1=&lt;hex HMAC-SHA256(secret, "&lt;t&gt;." + raw body)&gt;</pre>
      <p class="fs-note">To check it, take t and the raw request body exactly as received, join them as t, a full stop, then the body, and compute HMAC-SHA256 with the hook's secret. The hex result must equal v1. Refuse calls whose t is more than 5 minutes old. X-FormSocial-Event names the event and X-FormSocial-Delivery is a unique id you can use to ignore repeats.</p>
      <p class="fs-note">A generic incoming hook expects the same header from the sender. A GitHub incoming hook checks X-Hub-Signature-256: sha256=&lt;hex HMAC-SHA256(secret, raw body)&gt;, which GitHub sends when you give it the secret.</p>
    </div>
  </section>
</div>`);
    q(this.root, '.fs-graph-hookgrid').append(this.out.root, this.inb.root);
  }

  show(): void {
    setHidden(this.root, false);
    if (this.loaded) return;
    this.loaded = true;
    void loadCatalog().then(() => { void this.out.load(); void this.inb.load(); });
  }

  hide(): void { setHidden(this.root, true); }

  reload(): void { if (this.loaded) { void loadCatalog(true); void this.out.load(); void this.inb.load(); } }

  onEvent(d: HookEventData): void {
    if (!this.loaded) return;
    this.out.onEvent(d, 'out');
    this.inb.onEvent(d, 'in');
  }
}
