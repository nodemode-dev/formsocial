import { api } from '../../api/client';
import type { Post } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { el, patchList, q, setChecked, setClass, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { cloneGraph, errCode, errText, needsPost, recipesApi, type Problem, type Recipe, type Run } from './data';
import { Diagram, TRIGGER_ID } from './diagram';
import { dialogs } from './dialogs';
import { type EditorHost, StepEditor, TriggerEditor } from './editor';
import { RunsPanel } from './runs';
import { catalog, loadCatalog, onCatalog } from './store';

const body = (r: Recipe): string => JSON.stringify({ n: r.name, d: r.description, t: r.trigger_kind, g: r.graph });

export class RecipePage implements EditorHost {
  readonly root: HTMLElement;
  readonly owner: boolean;
  private recipe: Recipe | null = null;
  private work: Recipe | null = null;
  private selected = TRIGGER_ID;
  private problems: Problem[] = [];
  private checking = false;
  private checkTimer = 0;
  private checkSeq = 0;
  private saving = false;
  private loadSeq = 0;
  private readonly diagram: Diagram;
  private readonly stepEd: StepEditor;
  private readonly trigEd: TriggerEditor;
  private readonly runs: RunsPanel;
  private readonly titles = new Map<string, string>();
  private readonly asking = new Set<string>();

  constructor(private readonly ctx: ViewContext, private readonly back: () => void, private readonly open: (id: string) => void) {
    this.owner = ctx.user.role === 'owner';
    this.root = el(`<div class="fs-page fs-graph-page" hidden>
  <div class="fs-page-head">
    <div class="fs-graph-head-text"><button class="fs-link" type="button" data-act="back">${icon('chevronLeft', 14)}All recipes</button><h1 class="fs-page-title"></h1><p class="fs-page-sub"><span class="fs-badge" data-k="builtin">Built in</span><span data-k="sub"></span></p></div>
    <div class="fs-page-actions">
      <label class="fs-graph-onoff"><input class="fs-switch" type="checkbox" data-k="on" aria-label="Recipe on"><span data-k="onlabel">Off</span></label>
      <button class="fs-btn" type="button" data-act="run">${icon('play', 14)}Run now</button>
      <button class="fs-btn" type="button" data-act="dup">${icon('copy', 14)}Duplicate</button>
      <button class="fs-btn" type="button" data-act="reset">${icon('undo', 14)}Reset</button>
      <button class="fs-icon-btn" type="button" data-act="del" aria-label="Delete this recipe" title="Delete">${icon('trash', 16)}</button>
      <button class="fs-btn fs-btn-primary" type="button" data-act="save">Save</button>
    </div>
  </div>
  <div class="fs-graph-banner" role="alert" hidden><span>Someone changed this recipe since you opened it. Reload to see their version; your changes here will be lost.</span><button class="fs-btn fs-btn-sm" type="button" data-act="reload">Reload</button></div>
  <p class="fs-note is-error" data-k="loadmsg" hidden></p>
  <div class="fs-graph-work">
    <div class="fs-graph-left">
      <section class="fs-panel fs-graph-board">
        <div class="fs-panel-head"><span class="fs-panel-title">Steps</span><span class="fs-panel-count" data-k="count"></span><div class="fs-panel-tools"><span class="fs-note fs-graph-check" data-k="check" aria-live="polite"></span><button class="fs-btn fs-btn-sm" type="button" data-act="add">${icon('plus', 14)}Add step</button></div></div>
        <div class="fs-graph-board-body"></div>
        <div class="fs-graph-problems"></div>
      </section>
    </div>
    <aside class="fs-panel fs-graph-side"></aside>
  </div>
</div>`);
    this.diagram = new Diagram((id) => this.select(id));
    q(this.root, '.fs-graph-board-body').append(this.diagram.root);
    this.stepEd = new StepEditor(this);
    this.trigEd = new TriggerEditor(this);
    q(this.root, '.fs-graph-side').append(this.trigEd.root, this.stepEd.root);
    this.runs = new RunsPanel({ ctx, recipe: () => this.recipe, colour: (m) => this.diagram.setStates(m), runNow: () => void this.runNow(), postTitle: (id) => this.postTitle(id) });
    q(this.root, '.fs-graph-left').append(this.runs.root);
    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const a = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (a === 'back') this.back();
      else if (a === 'save') void this.save();
      else if (a === 'run') void this.runNow();
      else if (a === 'dup') void this.duplicate();
      else if (a === 'reset') void this.reset();
      else if (a === 'del') void this.removeRecipe();
      else if (a === 'reload') { const id = this.recipe?.id; if (id) void this.load(id, true); }
      else if (a === 'add') this.addStep();
      else if (a === 'goto') { const id = t.closest<HTMLElement>('[data-step]')?.dataset.step; this.select(id || TRIGGER_ID); this.diagram.focusSelected(); }
    });
    q(this.root, '[data-k="on"]').addEventListener('change', (e) => void this.setOn((e.target as HTMLInputElement).checked));
    onCatalog(() => { if (this.work) this.paint(); });
  }

  draft(): Recipe { return this.work as Recipe; }

  get id(): string { return this.recipe?.id ?? ''; }

  show(id: string): void {
    setHidden(this.root, false);
    if (this.recipe?.id === id) return;
    this.root.classList.add('is-loading');
    void this.load(id, false).finally(() => { this.root.classList.remove('is-loading'); });
  }

  hide(): void { setHidden(this.root, true); }

  onRun(run: Run): void { this.runs.onRun(run); }

  async load(id: string, force: boolean): Promise<void> {
    const seq = ++this.loadSeq;
    const msg = q(this.root, '[data-k="loadmsg"]');
    try {
      const [r] = await Promise.all([recipesApi.get(id), loadCatalog(force)]);
      if (seq !== this.loadSeq) return;
      this.recipe = r;
      this.work = { ...r, graph: cloneGraph(r.graph) };
      this.selected = TRIGGER_ID;
      this.problems = [];
      this.trigEd.reset();
      setHidden(msg, true);
      setHidden(q(this.root, '.fs-graph-banner'), true);
      this.ctx.setTitle(r.name);
      this.paint();
      this.diagram.select(TRIGGER_ID);
      this.check(0);
      void this.runs.load();
    } catch (e) {
      if (seq !== this.loadSeq) return;
      setText(msg, errText(e, 'This recipe could not be read. Go back to the list and try again.'));
      setHidden(msg, false);
    }
  }

  private dirty(): boolean { return !!this.recipe && !!this.work && body(this.recipe) !== body(this.work); }

  problemsFor(id: string): string[] { return this.problems.filter((p) => p.step === id).map((p) => p.message); }

  changed(): void {
    this.paint();
    this.check(400);
  }

  private check(delay: number): void {
    window.clearTimeout(this.checkTimer);
    this.checking = true;
    this.paintSave();
    this.checkTimer = window.setTimeout(() => void this.runCheck(), delay);
  }

  private async runCheck(): Promise<void> {
    const w = this.work;
    if (!w) return;
    const seq = ++this.checkSeq;
    try {
      const out = await recipesApi.validate(w.trigger_kind, w.graph);
      if (seq !== this.checkSeq) return;
      this.problems = out.problems ?? [];
      if (!out.ok && !this.problems.length) this.problems = [{ step: '', message: 'FormSocial found a problem but did not say which. Check every step.' }];
    } catch (e) {
      if (seq !== this.checkSeq) return;
      this.problems = [{ step: '', message: errText(e, 'The recipe could not be checked. Try again in a moment.') }];
    }
    this.checking = false;
    this.paint();
  }

  private paint(): void {
    const r = this.recipe, w = this.work;
    if (!r || !w) return;
    setText(q(this.root, '.fs-page-title'), w.name || 'Untitled recipe');
    setHidden(q(this.root, '[data-k="builtin"]'), !r.builtin);
    setText(q(this.root, '[data-k="sub"]'), w.description);
    const on = q<HTMLInputElement>(this.root, '[data-k="on"]');
    setChecked(on, r.enabled);
    setDisabled(on, !this.owner);
    setText(q(this.root, '[data-k="onlabel"]'), r.enabled ? 'On' : 'Off');
    setHidden(q(this.root, '[data-act="reset"]'), !r.builtin);
    for (const a of ['dup', 'reset', 'del', 'add']) setDisabled(q<HTMLButtonElement>(this.root, `[data-act="${a}"]`), !this.owner);
    setText(q(this.root, '[data-k="count"]'), String(w.graph.steps.length));
    const tTitle = catalog.triggers.find((t) => t.kind === w.trigger_kind)?.title ?? w.trigger_kind;
    this.diagram.setGraph({ kind: w.trigger_kind, title: tTitle }, w.graph.steps, catalog.kinds);
    this.diagram.setProblems(new Set(this.problems.map((p) => p.step || TRIGGER_ID)));
    if (!w.graph.steps.some((s) => s.id === this.selected)) this.selected = TRIGGER_ID;
    setHidden(this.trigEd.root, this.selected !== TRIGGER_ID);
    setHidden(this.stepEd.root, this.selected === TRIGGER_ID);
    if (this.selected === TRIGGER_ID) this.trigEd.paint(); else this.stepEd.show(this.selected);
    const list = q(this.root, '.fs-graph-problems');
    patchList(list, this.problems, {
      key: (p) => `${p.step}|${p.message}`,
      create: (p) => {
        const n = el(`<button class="fs-graph-problem" type="button" data-act="goto">${icon('warn', 14)}<span data-k="text"></span></button>`);
        n.dataset.step = p.step;
        setText(q(n, '[data-k="text"]'), p.message);
        return n;
      },
      update: () => undefined,
    });
    this.paintSave();
  }

  private paintSave(): void {
    const save = q<HTMLButtonElement>(this.root, '[data-act="save"]');
    const dirty = this.dirty();
    const bad = this.problems.length > 0;
    setDisabled(save, !this.owner || !dirty || bad || this.checking || this.saving);
    setText(save, this.saving ? 'Saving...' : 'Save');
    save.title = !this.owner ? 'Only the owner can change recipes.' : bad ? 'Fix the problems first.' : !dirty ? 'Nothing changed yet.' : '';
    const check = q(this.root, '[data-k="check"]');
    setText(check, this.checking ? 'Checking...' : bad ? `${this.problems.length} problem${this.problems.length > 1 ? 's' : ''} to fix` : dirty ? 'Ready to save' : 'Saved');
    setClass(check, 'is-error', !this.checking && bad);
  }

  select(id: string): void {
    this.selected = id;
    this.diagram.select(id);
    this.paint();
  }

  rename(from: string, to: string): string {
    const w = this.work;
    if (!w) return '';
    if (!/^[A-Za-z0-9_-]{1,40}$/.test(to)) return 'Use letters, digits, - or _ only, up to 40.';
    if (w.graph.steps.some((s) => s.id === to)) return `Another step is already called "${to}". Pick another id.`;
    for (const s of w.graph.steps) {
      if (s.id === from) s.id = to;
      s.needs = s.needs.map((n) => (n === from ? to : n));
    }
    this.selected = to;
    this.diagram.select(to);
    this.changed();
    return '';
  }

  move(id: string, by: number): void {
    const steps = this.work?.graph.steps;
    if (!steps) return;
    const i = steps.findIndex((s) => s.id === id);
    const j = i + by;
    if (i < 0 || j < 0 || j >= steps.length) return;
    const [s] = steps.splice(i, 1);
    if (s) steps.splice(j, 0, s);
    this.changed();
  }

  remove(id: string): void {
    const w = this.work;
    if (!w) return;
    const i = w.graph.steps.findIndex((s) => s.id === id);
    w.graph.steps = w.graph.steps.filter((s) => s.id !== id);
    for (const s of w.graph.steps) s.needs = s.needs.filter((n) => n !== id);
    const next = w.graph.steps[Math.max(0, i - 1)]?.id ?? TRIGGER_ID;
    this.selected = next;
    this.diagram.select(next);
    this.changed();
    this.diagram.focusSelected();
  }

  private addStep(): void {
    const w = this.work;
    if (!w || !this.owner) return;
    let n = w.graph.steps.length + 1;
    while (w.graph.steps.some((s) => s.id === `step-${n}`)) n += 1;
    const id = `step-${n}`;
    const after = w.graph.steps.findIndex((s) => s.id === this.selected);
    const step = { id, kind: 'note', name: 'New step', with: { text: '' } as Record<string, string>, needs: after >= 0 ? [this.selected] : [], on_fail: '' };
    w.graph.steps.splice(after >= 0 ? after + 1 : w.graph.steps.length, 0, step);
    this.selected = id;
    this.diagram.select(id);
    this.changed();
    this.stepEd.focusName();
  }

  private async save(): Promise<void> {
    const w = this.work;
    if (!w || !this.dirty() || this.problems.length) return;
    this.saving = true;
    this.paintSave();
    try {
      const r = await recipesApi.save(w);
      this.recipe = r;
      this.work = { ...r, graph: cloneGraph(r.graph) };
      this.trigEd.reset();
      this.ctx.toast('Recipe saved.');
      this.ctx.setTitle(r.name);
    } catch (e) {
      if (errCode(e) === 'stale') setHidden(q(this.root, '.fs-graph-banner'), false);
      else this.problems = [{ step: '', message: errText(e) }];
    } finally {
      this.saving = false;
      this.paint();
    }
  }

  private async setOn(on: boolean): Promise<void> {
    const r = this.recipe;
    if (!r) return;
    try {
      const out = await recipesApi.setOn(r.id, on);
      this.recipe = out;
      if (this.work) { this.work.rev = out.rev; this.work.enabled = out.enabled; this.work.updated_at = out.updated_at; }
      this.ctx.toast(on ? 'Recipe turned on.' : 'Recipe turned off.');
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
    this.paint();
  }

  private async runNow(): Promise<void> {
    const r = this.recipe;
    if (!r) return;
    const post = await dialogs.run().ask(r.name, !needsPost(r.graph));
    if (post === null) return;
    try {
      const run = await recipesApi.run(r.id, post);
      this.ctx.toast('The run started.');
      await this.runs.pick(run.id, run);
      this.runs.root.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async duplicate(): Promise<void> {
    const w = this.work;
    if (!w) return;
    try {
      const r = await recipesApi.create({ name: `Copy of ${w.name}`.slice(0, 120), description: w.description, trigger_kind: w.trigger_kind, graph: cloneGraph(w.graph) as unknown as Record<string, unknown>, enabled: false });
      this.ctx.toast('Copy made. It is off until you turn it on.');
      this.open(r.id);
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async reset(): Promise<void> {
    const r = this.recipe;
    if (!r?.builtin) return;
    if (!await this.ctx.confirm('Reset this recipe?', `"${r.name}" goes back to how FormSocial ships it, and it is turned off. Your changes to it are lost.`, 'Reset', true)) return;
    try { await recipesApi.reset(r.id); this.ctx.toast('Recipe reset and turned off.'); void this.load(r.id, false); } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async removeRecipe(): Promise<void> {
    const r = this.recipe;
    if (!r) return;
    const text = r.builtin ? `Built-in recipes cannot be deleted. "${r.name}" will be turned off instead.` : `"${r.name}" and all of its runs are deleted. Runs going on now are cancelled.`;
    if (!await this.ctx.confirm(r.builtin ? 'Turn this recipe off?' : 'Delete this recipe?', text, r.builtin ? 'Turn off' : 'Delete', true)) return;
    try {
      const out = await recipesApi.remove(r.id);
      this.ctx.toast(out.message || 'Recipe deleted.');
      if (out.deleted) { this.recipe = null; this.work = null; this.back(); } else if (out.recipe) { this.recipe = out.recipe; if (this.work) { this.work.rev = out.recipe.rev; this.work.enabled = out.recipe.enabled; } this.paint(); }
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private postTitle(id: string): string {
    const t = this.titles.get(id);
    if (t !== undefined) return t;
    if (!this.asking.has(id)) {
      this.asking.add(id);
      void api.get<Post>(`/api/posts/${encodeURIComponent(id)}`).then((p) => { this.titles.set(id, p.title || 'Untitled post'); this.runs.names(); }, () => { this.titles.set(id, 'A post that is gone'); this.runs.names(); });
    }
    return 'Post';
  }
}
