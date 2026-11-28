import type { Topic } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { el, q, setChecked, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { errText, otherApi, recipesApi, type Run } from './data';
import { type HookEventData, HooksTab } from './hooks';
import { RecipeList } from './list';
import { RecipePage } from './page';

const SCHEDULER = 'recipes.scheduler';

export class Screen {
  readonly root: HTMLElement;
  readonly list: RecipeList;
  readonly page: RecipePage;
  readonly hooks: HooksTab;
  private readonly head: HTMLElement;
  private readonly listWrap: HTMLElement;
  private mode: 'list' | 'hooks' | 'recipe' = 'list';
  private listLoaded = false;
  private navTimer = 0;

  constructor(private readonly ctx: ViewContext) {
    this.root = el(`<div class="fs-graph">
  <div class="fs-page fs-graph-top">
    <div class="fs-page-head">
      <div><h1 class="fs-page-title">Recipes</h1><p class="fs-page-sub">Ready-made and your own step lists that render, publish and call webhooks for you.</p></div>
      <div class="fs-page-actions">
        <label class="fs-graph-onoff" title="Checks every 30 seconds for scheduled posts whose time has come"><input class="fs-switch" type="checkbox" data-k="sched" aria-label="Run recipes at publish time"><span data-k="schedtext">Publish-time checks: reading...</span></label>
      </div>
    </div>
    <p class="fs-note is-error" data-k="schedmsg" hidden></p>
    <div class="fs-seg is-quiet fs-graph-tabs" role="tablist" aria-label="Recipes or hooks"><button type="button" role="tab" data-tab="list" aria-pressed="true">Recipes</button><button type="button" role="tab" data-tab="hooks" aria-pressed="false">Hooks</button></div>
    <div class="fs-graph-listwrap"></div>
  </div>
</div>`);
    this.head = q(this.root, '.fs-graph-top');
    this.listWrap = q(this.root, '.fs-graph-listwrap');
    this.list = new RecipeList(ctx, (id) => ctx.go('graph', encodeURIComponent(id)));
    this.page = new RecipePage(ctx, () => ctx.go('graph'), (id) => ctx.go('graph', encodeURIComponent(id)));
    this.hooks = new HooksTab(ctx);
    this.listWrap.append(this.list.root);
    this.head.append(this.hooks.root);
    this.root.append(this.page.root);
    q(this.root, '.fs-graph-tabs').addEventListener('click', (e) => {
      const t = (e.target as HTMLElement).closest<HTMLElement>('[data-tab]')?.dataset.tab;
      if (t) ctx.go('graph', t === 'hooks' ? 'hooks' : '');
    });
    const sw = q<HTMLInputElement>(this.root, '[data-k="sched"]');
    setDisabled(sw, ctx.user.role !== 'owner');
    sw.addEventListener('change', () => void this.setScheduler(sw.checked));
    ctx.on<Run>('run' as Topic, (r) => this.onRun(r));
    ctx.on<HookEventData>('hook' as Topic, (d) => { if (d) this.hooks.onEvent(d); });
    void this.readScheduler();
  }

  show(rest: string): void {
    const head = decodeURIComponent(rest.split('/')[0] ?? '');
    this.mode = head === '' ? 'list' : head === 'hooks' ? 'hooks' : 'recipe';
    setHidden(this.head, this.mode === 'recipe');
    setHidden(this.listWrap, this.mode !== 'list');
    for (const b of Array.from(q(this.root, '.fs-graph-tabs').children) as HTMLElement[]) {
      const on = b.dataset.tab === this.mode;
      b.setAttribute('aria-pressed', String(on));
      b.setAttribute('aria-selected', String(on));
    }
    if (this.mode === 'hooks') this.hooks.show(); else this.hooks.hide();
    if (this.mode === 'recipe') this.page.show(head); else this.page.hide();
    if (this.mode === 'list') {
      this.ctx.setTitle('Recipes');
      this.listLoaded = true;
      void this.list.load();
    }
    if (this.mode === 'hooks') this.ctx.setTitle('Hooks');
  }

  reload(): void {
    void this.list.load();
    this.hooks.reload();
    if (this.page.id) void this.page.load(this.page.id, true);
    void this.readScheduler();
  }

  private onRun(r: Run): void {
    if (!r?.id) return;
    this.list.onRun(r);
    this.page.onRun(r);
    window.clearTimeout(this.navTimer);
    this.navTimer = window.setTimeout(() => this.ctx.refreshNav(), 500);
  }

  private async readScheduler(): Promise<void> {
    const msg = q(this.root, '[data-k="schedmsg"]');
    try {
      const v = await otherApi.settings();
      this.paintScheduler((v[SCHEDULER] ?? '').toLowerCase() !== 'off');
      setHidden(msg, true);
    } catch (e) { setText(q(this.root, '[data-k="schedtext"]'), 'Publish-time checks: not known'); setText(msg, errText(e, 'The scheduler setting could not be read.')); setHidden(msg, false); }
  }

  private paintScheduler(on: boolean): void {
    setChecked(q<HTMLInputElement>(this.root, '[data-k="sched"]'), on);
    setText(q(this.root, '[data-k="schedtext"]'), on ? 'Publish-time checks: on' : 'Publish-time checks: off');
  }

  private async setScheduler(on: boolean): Promise<void> {
    try {
      const v = await otherApi.setSetting(SCHEDULER, on ? 'on' : 'off');
      this.paintScheduler((v[SCHEDULER] ?? '').toLowerCase() !== 'off');
      this.ctx.toast(on ? 'Recipes start again when a scheduled post reaches its time.' : 'Publish-time checks are off. Scheduled posts will not start recipes until you turn this on.');
    } catch (e) { this.ctx.toast(errText(e), 'error'); void this.readScheduler(); }
  }
}

export async function liveRuns(): Promise<number> {
  try { return (await recipesApi.runs('', 200)).filter((r) => r.status === 'running' || r.status === 'waiting').length; } catch { return 0; }
}
