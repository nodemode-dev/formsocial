import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, escapeHtml, patchList, q, setChecked, setDisabled, setHidden, setText, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { Recipe, Step } from './data';
import { buildField, type FieldItem, PlaceholderPop, placeholdersFor, toggleChip, updateField } from './fields';
import { catalog } from './store';

export interface EditorHost {
  owner: boolean;
  draft(): Recipe;
  changed(): void;
  problemsFor(id: string): string[];
  rename(from: string, to: string): string;
  move(id: string, by: number): void;
  remove(id: string): void;
}

let pop: PlaceholderPop | null = null;
const phPop = (): PlaceholderPop => (pop ??= new PlaceholderPop());

const fieldProblem = (problems: string[], name: string): string => problems.find((p) => p.includes(`"${name}"`)) ?? '';

export class StepEditor {
  readonly root: HTMLElement;
  private stepId = '';
  private readonly name: HTMLInputElement;
  private readonly idIn: HTMLInputElement;
  private readonly idMsg: HTMLElement;
  private readonly kindSel: HTMLSelectElement;
  private readonly help: HTMLElement;
  private readonly fields: HTMLElement;
  private readonly needs: HTMLElement;
  private readonly needsNone: HTMLElement;
  private readonly fail: HTMLElement;
  private readonly tries: HTMLInputElement;
  private readonly probs: HTMLElement;

  constructor(private readonly host: EditorHost) {
    this.root = el(`<div class="fs-graph-ed">
  <div class="fs-panel-head"><span class="fs-panel-title">Step</span><div class="fs-panel-tools">
    <button class="fs-icon-btn is-sm" type="button" data-act="up" aria-label="Move this step up" title="Move up">${icon('chevronUp', 14)}</button>
    <button class="fs-icon-btn is-sm" type="button" data-act="down" aria-label="Move this step down" title="Move down">${icon('chevronDown', 14)}</button>
    <button class="fs-icon-btn is-sm" type="button" data-act="remove" aria-label="Remove this step" title="Remove this step">${icon('trash', 14)}</button>
  </div></div>
  <div class="fs-graph-ed-body">
    <div class="fs-graph-probs" aria-live="polite"></div>
    <label class="fs-field is-stack"><span>Name</span><input class="fs-input" type="text" data-k="name"></label>
    <label class="fs-field is-stack"><span>Step id, used in placeholders</span><input class="fs-input is-mono" type="text" spellcheck="false" maxlength="40" data-k="id"></label>
    <p class="fs-note is-error" data-k="idmsg" hidden></p>
    <div class="fs-field is-stack"><span>What it does</span><select aria-label="Step kind" data-k="kind"></select></div>
    <p class="fs-note" data-k="help"></p>
    <div class="fs-graph-fields"></div>
    <div class="fs-graph-sub">Runs after</div>
    <div class="fs-graph-needs" role="group" aria-label="Runs after"></div>
    <p class="fs-note" data-k="needsnone">No earlier steps. This step starts with the trigger.</p>
    <div class="fs-graph-sub">If it fails</div>
    <div class="fs-graph-fail-row"><div class="fs-seg is-quiet" role="group" aria-label="If it fails"><button type="button" data-fail="stop">Stop the run</button><button type="button" data-fail="continue">Carry on</button><button type="button" data-fail="retry">Try again</button></div>
    <div class="fs-num fs-graph-tries"><input type="number" min="1" max="5" step="1" aria-label="Tries again"><span class="fs-unit">times</span></div></div>
  </div>
</div>`);
    this.name = q<HTMLInputElement>(this.root, '[data-k="name"]');
    this.idIn = q<HTMLInputElement>(this.root, '[data-k="id"]');
    this.idMsg = q(this.root, '[data-k="idmsg"]');
    this.kindSel = q<HTMLSelectElement>(this.root, '[data-k="kind"]');
    this.help = q(this.root, '[data-k="help"]');
    this.fields = q(this.root, '.fs-graph-fields');
    this.needs = q(this.root, '.fs-graph-needs');
    this.needsNone = q(this.root, '[data-k="needsnone"]');
    this.fail = q(this.root, '.fs-seg');
    this.tries = q<HTMLInputElement>(this.root, '.fs-graph-tries input');
    this.probs = q(this.root, '.fs-graph-probs');
    enhanceSelect(this.kindSel);

    this.name.addEventListener('input', () => { const s = this.step(); if (s) { s.name = this.name.value; this.host.changed(); } });
    this.idIn.addEventListener('input', () => { this.idIn.value = this.idIn.value.replace(/[^A-Za-z0-9_-]/g, ''); });
    this.idIn.addEventListener('change', () => {
      const to = this.idIn.value.trim();
      if (!to || to === this.stepId) { this.idIn.value = this.stepId; setHidden(this.idMsg, true); return; }
      const why = this.host.rename(this.stepId, to);
      setText(this.idMsg, why);
      setHidden(this.idMsg, !why);
      if (why) this.idIn.value = this.stepId;
    });
    this.kindSel.addEventListener('change', () => {
      const s = this.step();
      if (!s || s.kind === this.kindSel.value) return;
      const keep = new Set((catalog.kinds.find((k) => k.kind === this.kindSel.value)?.fields ?? []).map((f) => f.name));
      s.kind = this.kindSel.value;
      for (const k of Object.keys(s.with)) if (!keep.has(k)) delete s.with[k];
      this.host.changed();
    });
    const setWith = (name: string, v: string): void => {
      const s = this.step();
      if (!s) return;
      if (v) s.with[name] = v; else delete s.with[name];
      this.host.changed();
    };
    this.fields.addEventListener('input', (e) => { const t = e.target as HTMLInputElement; if (t.dataset.field && t.tagName !== 'SELECT') setWith(t.dataset.field, t.value); });
    this.fields.addEventListener('change', (e) => { const t = e.target as HTMLSelectElement; if (t.dataset.field && t.tagName === 'SELECT') setWith(t.dataset.field, t.value); });
    this.fields.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const chip = t.closest<HTMLElement>('[data-chip]');
      if (chip?.dataset.chip) { const s = this.step(); if (s) setWith('platforms', toggleChip(s.with.platforms ?? '', chip.dataset.chip)); return; }
      const ph = t.closest<HTMLElement>('[data-ph-for]');
      const input = ph?.parentElement?.querySelector<HTMLInputElement>('.fs-input[data-field]');
      if (ph && input) phPop().open(ph, input, placeholdersFor(this.host.draft().graph, this.host.draft().trigger_kind, this.stepId));
    });
    this.needs.addEventListener('change', (e) => {
      const t = e.target as HTMLInputElement;
      const s = this.step();
      const id = t.closest<HTMLElement>('[data-key]')?.dataset.key;
      if (!s || !id) return;
      s.needs = t.checked ? [...s.needs.filter((n) => n !== id), id] : s.needs.filter((n) => n !== id);
      this.host.changed();
    });
    this.fail.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-fail]');
      const s = this.step();
      if (!b || !s || !this.host.owner) return;
      s.on_fail = b.dataset.fail === 'retry' ? `retry:${this.triesValue()}` : b.dataset.fail === 'continue' ? 'continue' : '';
      this.host.changed();
    });
    this.tries.addEventListener('change', () => { const s = this.step(); if (s?.on_fail.startsWith('retry')) { s.on_fail = `retry:${this.triesValue()}`; this.host.changed(); } });
    this.root.addEventListener('click', (e) => {
      const a = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act;
      if (!a || !this.stepId) return;
      if (a === 'up') this.host.move(this.stepId, -1);
      if (a === 'down') this.host.move(this.stepId, 1);
      if (a === 'remove') this.host.remove(this.stepId);
    });
  }

  private triesValue(): number { return Math.min(5, Math.max(1, Math.round(Number(this.tries.value) || 2))); }

  private step(): Step | undefined { return this.host.draft().graph.steps.find((s) => s.id === this.stepId); }

  show(id: string): void { this.stepId = id; this.paint(); }

  focusName(): void { this.name.focus(); this.name.select(); }

  paint(): void {
    const s = this.step();
    if (!s) return;
    const owner = this.host.owner;
    const steps = this.host.draft().graph.steps;
    const at = steps.indexOf(s);
    setValue(this.name, s.name);
    this.name.readOnly = !owner;
    if (document.activeElement !== this.idIn) { this.idIn.value = s.id; setHidden(this.idMsg, true); }
    this.idIn.readOnly = !owner;
    const kopts = catalog.kinds.map((k) => [k.kind, k.title] as const);
    if (!kopts.some(([k]) => k === s.kind)) kopts.push([s.kind, `${s.kind} (not known)`] as const);
    const key = kopts.map((k) => k.join('=')).join('|');
    if (this.kindSel.dataset.opts !== key) {
      this.kindSel.dataset.opts = key;
      this.kindSel.replaceChildren(...kopts.map(([v, l]) => { const o = document.createElement('option'); o.value = v; o.textContent = l; return o; }));
    }
    if (this.kindSel.value !== s.kind) this.kindSel.value = s.kind;
    setDisabled(this.kindSel, !owner);
    const kind = catalog.kinds.find((k) => k.kind === s.kind);
    setText(this.help, kind?.help ?? '');
    const problems = this.host.problemsFor(s.id);
    const items: FieldItem[] = (kind?.fields ?? []).map((f) => ({ key: `${s.kind}:${f.name}`, field: f, ctx: { stepKind: s.kind, scope: 'step' } }));
    patchList(this.fields, items, { key: (i) => i.key, create: (i) => buildField(i), update: () => undefined });
    for (const i of items) {
      const n = this.fields.querySelector<HTMLElement>(`[data-key="${CSS.escape(i.key)}"]`);
      if (n) updateField(n, i, s.with[i.field.name] ?? '', owner, fieldProblem(problems, i.field.name));
    }
    const earlier = steps.slice(0, at).map((x) => x.id);
    const later = s.needs.filter((n) => !earlier.includes(n));
    const choices = [...earlier, ...later];
    patchList(this.needs, choices, {
      key: (id) => id,
      create: () => el('<label class="fs-check"><input type="checkbox"><span></span></label>'),
      update: () => undefined,
    });
    for (const id of choices) {
      const n = this.needs.querySelector<HTMLElement>(`[data-key="${CSS.escape(id)}"]`);
      if (!n) continue;
      const other = steps.find((x) => x.id === id);
      setText(q(n, 'span'), other ? `${other.name || other.id}${earlier.includes(id) ? '' : ' (comes later)'}` : `${id} (missing)`);
      const box = q<HTMLInputElement>(n, 'input');
      setChecked(box, s.needs.includes(id));
      setDisabled(box, !owner);
    }
    setHidden(this.needsNone, choices.length > 0);
    const mode = s.on_fail.startsWith('retry') ? 'retry' : s.on_fail === 'continue' ? 'continue' : 'stop';
    for (const b of Array.from(this.fail.children) as HTMLButtonElement[]) { b.setAttribute('aria-pressed', String(b.dataset.fail === mode)); setDisabled(b, !owner); }
    const n = Number(s.on_fail.split(':')[1] ?? '');
    if (document.activeElement !== this.tries) this.tries.value = String(n >= 1 ? n : 2);
    setHidden(q(this.root, '.fs-graph-tries'), mode !== 'retry');
    setDisabled(this.tries, !owner);
    const general = problems.filter((p) => !items.some((i) => p.includes(`"${i.field.name}"`)));
    patchList(this.probs, general, { key: (p) => p, create: (p) => { const x = el('<p class="fs-note is-error"></p>'); setText(x, p); return x; }, update: () => undefined });
    for (const b of Array.from(this.root.querySelectorAll<HTMLButtonElement>('[data-act]'))) setDisabled(b, !owner);
    setDisabled(q<HTMLButtonElement>(this.root, '[data-act="up"]'), !owner || at <= 0);
    setDisabled(q<HTMLButtonElement>(this.root, '[data-act="down"]'), !owner || at >= steps.length - 1);
  }
}

const COND_KEYS: Array<[string, string]> = [
  ['app_id', 'The post is about this app (app id)'],
  ['series', 'The post is in this series'],
  ['status', 'The post has this status'],
  ['has_platform', 'The post has a version for this platform id'],
  ['has_video', 'The post has a video (true or false)'],
  ['trigger.action', 'A trigger value equals this (trigger.<name>)'],
];

interface Cond { rid: string; key: string; value: string }

export class TriggerEditor {
  readonly root: HTMLElement;
  private readonly name: HTMLInputElement;
  private readonly desc: HTMLTextAreaElement;
  private readonly kindSel: HTMLSelectElement;
  private readonly help: HTMLElement;
  private readonly fields: HTMLElement;
  private readonly conds: HTMLElement;
  private readonly condsNone: HTMLElement;
  private readonly addCond: HTMLButtonElement;
  private readonly probs: HTMLElement;
  private rows: Cond[] = [];
  private rowsFor = '';
  private seq = 0;

  constructor(private readonly host: EditorHost) {
    this.root = el(`<div class="fs-graph-ed">
  <div class="fs-panel-head"><span class="fs-panel-title">Recipe and trigger</span></div>
  <div class="fs-graph-ed-body">
    <div class="fs-graph-probs" aria-live="polite"></div>
    <label class="fs-field is-stack"><span>Name</span><input class="fs-input" type="text" maxlength="120" data-k="name"></label>
    <label class="fs-field is-stack"><span>What it is for</span><textarea class="fs-input" rows="2" data-k="desc"></textarea></label>
    <div class="fs-field is-stack"><span>Starts when</span><select aria-label="Trigger" data-k="kind"></select></div>
    <p class="fs-note" data-k="help"></p>
    <div class="fs-graph-fields"></div>
    <div class="fs-graph-sub">Only when all of these hold</div>
    <datalist id="fs-graph-cond-keys">${COND_KEYS.map(([k, l]) => `<option value="${escapeHtml(k)}">${escapeHtml(l)}</option>`).join('')}</datalist>
    <div class="fs-graph-conds"></div>
    <p class="fs-note" data-k="condsnone">No conditions. The recipe runs every time the trigger happens.</p>
    <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="cond">${icon('plus', 14)}Add a condition</button>
  </div>
</div>`);
    this.name = q<HTMLInputElement>(this.root, '[data-k="name"]');
    this.desc = q<HTMLTextAreaElement>(this.root, '[data-k="desc"]');
    this.kindSel = q<HTMLSelectElement>(this.root, '[data-k="kind"]');
    this.help = q(this.root, '[data-k="help"]');
    this.fields = q(this.root, '.fs-graph-fields');
    this.conds = q(this.root, '.fs-graph-conds');
    this.condsNone = q(this.root, '[data-k="condsnone"]');
    this.addCond = q<HTMLButtonElement>(this.root, '[data-act="cond"]');
    this.probs = q(this.root, '.fs-graph-probs');
    enhanceSelect(this.kindSel);
    this.name.addEventListener('input', () => { this.host.draft().name = this.name.value; this.host.changed(); });
    this.desc.addEventListener('input', () => { this.host.draft().description = this.desc.value; this.host.changed(); });
    this.kindSel.addEventListener('change', () => {
      const r = this.host.draft();
      if (r.trigger_kind === this.kindSel.value) return;
      r.trigger_kind = this.kindSel.value;
      const keep = new Set((catalog.triggers.find((t) => t.kind === r.trigger_kind)?.fields ?? []).map((f) => f.name));
      for (const k of Object.keys(r.graph.trigger)) if (!keep.has(k)) delete r.graph.trigger[k];
      delete r.graph.trigger.kind;
      this.host.changed();
    });
    const setOpt = (name: string, v: string): void => { const t = this.host.draft().graph.trigger; if (v) t[name] = v; else delete t[name]; this.host.changed(); };
    this.fields.addEventListener('input', (e) => { const t = e.target as HTMLInputElement; if (t.dataset.field && t.tagName !== 'SELECT') setOpt(t.dataset.field, t.value); });
    this.fields.addEventListener('change', (e) => { const t = e.target as HTMLSelectElement; if (t.dataset.field && t.tagName === 'SELECT') setOpt(t.dataset.field, t.value); });
    this.fields.addEventListener('click', (e) => {
      const ph = (e.target as HTMLElement).closest<HTMLElement>('[data-ph-for]');
      const input = ph?.parentElement?.querySelector<HTMLInputElement>('.fs-input[data-field]');
      if (ph && input) phPop().open(ph, input, placeholdersFor(this.host.draft().graph, this.host.draft().trigger_kind, null));
    });
    this.addCond.addEventListener('click', () => {
      this.rows.push({ rid: `c${++this.seq}`, key: '', value: '' });
      this.paint();
      (this.conds.lastElementChild?.querySelector('input') as HTMLInputElement | null)?.focus();
    });
    this.conds.addEventListener('input', (e) => {
      const t = e.target as HTMLInputElement;
      const row = this.rows.find((r) => r.rid === t.closest<HTMLElement>('[data-key]')?.dataset.key);
      if (!row) return;
      if (t.dataset.c === 'key') row.key = t.value.trim(); else row.value = t.value;
      this.syncConds();
    });
    this.conds.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-act="uncond"]');
      const rid = b?.closest<HTMLElement>('[data-key]')?.dataset.key;
      if (!rid) return;
      this.rows = this.rows.filter((r) => r.rid !== rid);
      this.syncConds();
      this.paint();
    });
  }

  private syncConds(): void {
    const out: Record<string, string> = {};
    for (const r of this.rows) if (r.key) out[r.key] = r.value;
    this.host.draft().graph.if = out;
    this.host.changed();
  }

  reset(): void { this.rowsFor = ''; }

  paint(): void {
    const r = this.host.draft();
    const owner = this.host.owner;
    setValue(this.name, r.name);
    if (this.desc.value !== r.description && document.activeElement !== this.desc) this.desc.value = r.description;
    this.name.readOnly = !owner;
    this.desc.readOnly = !owner;
    const topts = catalog.triggers.map((t) => [t.kind, t.title] as const);
    if (!topts.some(([k]) => k === r.trigger_kind)) topts.push([r.trigger_kind, r.trigger_kind] as const);
    const key = topts.map((k) => k.join('=')).join('|');
    if (this.kindSel.dataset.opts !== key) {
      this.kindSel.dataset.opts = key;
      this.kindSel.replaceChildren(...topts.map(([v, l]) => { const o = document.createElement('option'); o.value = v; o.textContent = l; return o; }));
    }
    if (this.kindSel.value !== r.trigger_kind) this.kindSel.value = r.trigger_kind;
    setDisabled(this.kindSel, !owner);
    const t = catalog.triggers.find((x) => x.kind === r.trigger_kind);
    setText(this.help, t?.help ?? '');
    const problems = this.host.problemsFor('');
    const items: FieldItem[] = (t?.fields ?? []).map((f) => ({ key: `t:${r.trigger_kind}:${f.name}`, field: f, ctx: { stepKind: '', scope: 'trigger' } }));
    patchList(this.fields, items, { key: (i) => i.key, create: (i) => buildField(i), update: () => undefined });
    for (const i of items) {
      const n = this.fields.querySelector<HTMLElement>(`[data-key="${CSS.escape(i.key)}"]`);
      if (n) updateField(n, i, r.graph.trigger[i.field.name] ?? '', owner, fieldProblem(problems, i.field.name));
    }
    const sig = `${r.id}:${r.rev}`;
    if (this.rowsFor !== sig) {
      this.rowsFor = sig;
      this.rows = Object.entries(r.graph.if ?? {}).map(([k, v]) => ({ rid: `c${++this.seq}`, key: k, value: v }));
    }
    patchList(this.conds, this.rows, {
      key: (c) => c.rid,
      create: () => el(`<div class="fs-graph-cond"><input class="fs-input is-mono" type="text" list="fs-graph-cond-keys" spellcheck="false" placeholder="series" aria-label="What to check" data-c="key"><span class="fs-graph-eq">is</span><input class="fs-input" type="text" spellcheck="false" placeholder="launch" aria-label="Value" data-c="value"><button class="fs-icon-btn is-sm" type="button" data-act="uncond" aria-label="Remove this condition">${icon('close', 14)}</button></div>`),
      update: () => undefined,
    });
    for (const c of this.rows) {
      const n = this.conds.querySelector<HTMLElement>(`[data-key="${c.rid}"]`);
      if (!n) continue;
      const [k, v] = Array.from(n.querySelectorAll<HTMLInputElement>('input'));
      if (k) { setValue(k, c.key); k.readOnly = !owner; }
      if (v) { setValue(v, c.value); v.readOnly = !owner; }
      setDisabled(q<HTMLButtonElement>(n, 'button'), !owner);
    }
    setHidden(this.condsNone, this.rows.length > 0);
    setDisabled(this.addCond, !owner);
    const general = problems.filter((p) => !items.some((i) => p.includes(`"${i.field.name}"`)));
    patchList(this.probs, general, { key: (p) => p, create: (p) => { const x = el('<p class="fs-note is-error"></p>'); setText(x, p); return x; }, update: () => undefined });
  }
}
