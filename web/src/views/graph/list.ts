import type { ViewContext } from '../../ui/frame/api';
import { el, patchList, q, setChecked, setDisabled, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { ago, cloneGraph, errText, recipesApi, RUN_BADGE, RUN_STATE, TRIGGER_ICON, triggerWords, type Recipe, type Run } from './data';
import { catalog, loadCatalog } from './store';

export class RecipeList {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly msg: HTMLElement;
  private readonly owner: boolean;
  private recipes: Recipe[] = [];
  private last = new Map<string, Run>();
  private loaded = false;

  constructor(private readonly ctx: ViewContext, private readonly open: (id: string) => void) {
    this.owner = ctx.user.role === 'owner';
    this.root = el(`<section class="fs-section fs-graph-list-sec">
  <div class="fs-section-head"><h2 class="fs-section-title">Recipes</h2><button class="fs-btn fs-btn-sm" type="button" data-act="new">${icon('plus', 14)}New recipe</button></div>
  <p class="fs-note is-error" hidden></p>
  <div class="fs-list fs-graph-rlist" aria-label="Recipes"></div>
  <div class="fs-graph-skel" aria-hidden="true"><div class="fs-graph-skel-row"></div><div class="fs-graph-skel-row"></div><div class="fs-graph-skel-row"></div><div class="fs-graph-skel-row"></div><div class="fs-graph-skel-row"></div><div class="fs-graph-skel-row"></div></div>
</section>`);
    this.list = q(this.root, '.fs-graph-rlist');
    this.msg = q(this.root, '.fs-note.is-error');
    setDisabled(q<HTMLButtonElement>(this.root, '[data-act="new"]'), !this.owner);
    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      const r = this.recipes.find((x) => x.id === t.closest<HTMLElement>('.fs-graph-rrow')?.dataset.key);
      if (act === 'new') { void this.create(); return; }
      if (t.closest('.fs-switch')) return;
      if (act === 'dup' && r) { void this.duplicate(r); return; }
      if (act === 'reset' && r) { void this.reset(r); return; }
      if (act === 'del' && r) { void this.remove(r); return; }
      if (r) this.open(r.id);
    });
    this.list.addEventListener('change', (e) => {
      const t = e.target as HTMLInputElement;
      const r = this.recipes.find((x) => x.id === t.closest<HTMLElement>('.fs-graph-rrow')?.dataset.key);
      if (r && t.classList.contains('fs-switch')) void this.setOn(r, t.checked);
    });
    this.list.addEventListener('keydown', (e) => {
      if ((e.key === 'Enter' || e.key === ' ') && (e.target as HTMLElement).classList.contains('fs-graph-rrow')) {
        e.preventDefault();
        const id = (e.target as HTMLElement).dataset.key;
        if (id) this.open(id);
      }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        const rows = Array.from(this.list.children) as HTMLElement[];
        const at = rows.indexOf((e.target as HTMLElement).closest<HTMLElement>('.fs-graph-rrow') as HTMLElement);
        if (at < 0) return;
        e.preventDefault();
        rows[Math.max(0, Math.min(rows.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus();
      }
    });
  }

  async load(): Promise<void> {
    try {
      const [recipes, runs] = await Promise.all([recipesApi.list(), recipesApi.runs('', 200).catch(() => [] as Run[]), loadCatalog()]);
      this.recipes = recipes;
      this.last = new Map();
      for (const r of runs) if (!this.last.has(r.recipe_id)) this.last.set(r.recipe_id, r);
      this.loaded = true;
      setHidden(this.msg, true);
      this.paint();
    } catch (e) {
      setText(this.msg, errText(e, 'The recipes could not be read. Reload to try again.'));
      setHidden(this.msg, false);
    }
  }

  onRun(run: Run): void {
    const cur = this.last.get(run.recipe_id);
    if (!cur || cur.id === run.id || run.started_at >= cur.started_at) { this.last.set(run.recipe_id, run); this.paint(); }
  }

  private paint(): void {
    setHidden(q(this.root, '.fs-graph-skel'), this.loaded);
    patchList(this.list, this.recipes, {
      key: (r) => r.id,
      create: () => el(`<div class="fs-row fs-graph-rrow" tabindex="0" role="button">
  <span class="fs-row-icon"></span>
  <span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub" data-k="desc"></span><span class="fs-row-sub fs-graph-trig" data-k="trig"></span></span>
  <span class="fs-row-meta">
    <span class="fs-badge" data-k="builtin">Built in</span>
    <span class="fs-graph-last"><span class="fs-badge" data-k="last"></span><span class="fs-note" data-k="when"></span></span>
    <input class="fs-switch" type="checkbox">
    <button class="fs-icon-btn is-sm" type="button" data-act="dup" aria-label="Duplicate" title="Duplicate">${icon('copy', 14)}</button>
    <button class="fs-icon-btn is-sm" type="button" data-act="reset" aria-label="Reset to how it ships" title="Reset to how it ships">${icon('undo', 14)}</button>
    <button class="fs-icon-btn is-sm" type="button" data-act="del" aria-label="Delete" title="Delete">${icon('trash', 14)}</button>
  </span>
</div>`),
      update: () => undefined,
    });
    for (const n of Array.from(this.list.children) as HTMLElement[]) {
      const r = this.recipes.find((x) => x.id === n.dataset.key);
      if (!r) continue;
      const ic = q(n, '.fs-row-icon');
      const want = TRIGGER_ICON[r.trigger_kind] ?? 'graph';
      if (ic.dataset.icon !== want) { ic.dataset.icon = want; ic.innerHTML = icon(want, 16); }
      setText(q(n, '.fs-row-title'), r.name);
      setText(q(n, '[data-k="desc"]'), r.description);
      setText(q(n, '[data-k="trig"]'), `Starts when: ${triggerWords(r, catalog.triggers)} · ${r.graph.steps.length} step${r.graph.steps.length === 1 ? '' : 's'}`);
      setHidden(q(n, '[data-k="builtin"]'), !r.builtin);
      const run = this.last.get(r.id);
      const b = q(n, '[data-k="last"]');
      const st = run ? RUN_BADGE[run.status] ?? 'draft' : 'draft';
      if (b.dataset.st !== st) b.dataset.st = st;
      setText(b, run ? RUN_STATE[run.status] ?? run.status : 'Never run');
      setText(q(n, '[data-k="when"]'), run ? ago(run.started_at) : '');
      const sw = q<HTMLInputElement>(n, '.fs-switch');
      setChecked(sw, r.enabled);
      setDisabled(sw, !this.owner);
      sw.setAttribute('aria-label', `${r.name} is ${r.enabled ? 'on' : 'off'}`);
      setTitle(sw, r.enabled ? 'On: it runs when its trigger happens' : 'Off: it runs only when you press Run now');
      setHidden(q(n, '[data-act="reset"]'), !r.builtin);
      for (const x of Array.from(n.querySelectorAll<HTMLButtonElement>('[data-act]'))) setDisabled(x, !this.owner);
      const del = q<HTMLButtonElement>(n, '[data-act="del"]');
      setTitle(del, r.builtin ? 'Turn off (built-in recipes cannot be deleted)' : 'Delete');
    }
  }

  private replace(r: Recipe): void {
    const i = this.recipes.findIndex((x) => x.id === r.id);
    if (i >= 0) this.recipes[i] = r; else this.recipes.push(r);
    this.paint();
  }

  private async setOn(r: Recipe, on: boolean): Promise<void> {
    try { this.replace(await recipesApi.setOn(r.id, on)); this.ctx.toast(on ? `"${r.name}" is on.` : `"${r.name}" is off.`); } catch (e) { this.ctx.toast(errText(e), 'error', { label: 'Open it', run: () => this.open(r.id) }); this.paint(); }
  }

  private async create(): Promise<void> {
    const name = await this.ctx.prompt('New recipe', '', { label: 'Name', okLabel: 'Make it', placeholder: 'Tell the team chat when a post is published' });
    if (!name) return;
    try {
      const r = await recipesApi.create({ name, description: '', trigger_kind: 'manual', enabled: false, graph: { trigger: {}, if: {}, steps: [{ id: 'note', kind: 'note', name: 'Write a note', with: { text: 'Started for {{post.title}}' }, needs: [], on_fail: '' }] } });
      this.replace(r);
      this.open(r.id);
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async duplicate(r: Recipe): Promise<void> {
    try {
      const copy = await recipesApi.create({ name: `Copy of ${r.name}`.slice(0, 120), description: r.description, trigger_kind: r.trigger_kind, graph: cloneGraph(r.graph) as unknown as Record<string, unknown>, enabled: false });
      this.replace(copy);
      this.ctx.toast('Copy made. It is off until you turn it on.', 'info', { label: 'Open it', run: () => this.open(copy.id) });
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async reset(r: Recipe): Promise<void> {
    if (!await this.ctx.confirm('Reset this recipe?', `"${r.name}" goes back to how FormSocial ships it, and it is turned off. Your changes to it are lost.`, 'Reset', true)) return;
    try { this.replace(await recipesApi.reset(r.id)); this.ctx.toast('Recipe reset and turned off.'); } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async remove(r: Recipe): Promise<void> {
    const text = r.builtin ? `Built-in recipes cannot be deleted. "${r.name}" will be turned off instead.` : `"${r.name}" and all of its runs are deleted. Runs going on now are cancelled.`;
    if (!await this.ctx.confirm(r.builtin ? 'Turn this recipe off?' : 'Delete this recipe?', text, r.builtin ? 'Turn off' : 'Delete', true)) return;
    try {
      const out = await recipesApi.remove(r.id);
      if (out.deleted) { this.recipes = this.recipes.filter((x) => x.id !== r.id); this.paint(); this.ctx.toast('Recipe deleted.'); } else { if (out.recipe) this.replace(out.recipe); this.ctx.toast(out.message || 'Recipe turned off.'); }
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }
}
