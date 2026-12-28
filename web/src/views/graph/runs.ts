import type { ViewContext } from '../../ui/frame/api';
import { el, patchList, q, setClass, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { ago, copyText, errText, parseJson, recipesApi, RUN_BADGE, RUN_STATE, runTrigger, STEP_STATE, took, type Recipe, type Run } from './data';

export interface RunsHost {
  ctx: ViewContext;
  recipe(): Recipe | null;
  colour(states: Map<string, string> | null): void;
  runNow(): void;
  postTitle(id: string): string;
}

const flat = (json: string): string => {
  const v = parseJson<unknown>(json);
  if (v === null || v === undefined) return json || '';
  if (typeof v !== 'object') return String(v);
  return Object.entries(v as Record<string, unknown>).map(([k, x]) => `${k}: ${typeof x === 'object' ? JSON.stringify(x) : String(x)}`).join('\n');
};

export class RunsPanel {
  readonly root: HTMLElement;
  private readonly list: HTMLElement;
  private readonly empty: HTMLElement;
  private readonly msg: HTMLElement;
  private readonly detail: HTMLElement;
  private readonly steps: HTMLElement;
  private readonly log: HTMLElement;
  private readonly logMsg: HTMLElement;
  private readonly cancelBtn: HTMLButtonElement;
  private runs: Run[] = [];
  private selected: Run | null = null;
  private logTimer = 0;
  private token = 0;

  constructor(private readonly host: RunsHost) {
    this.root = el(`<section class="fs-section fs-graph-runs">
  <div class="fs-section-head"><h2 class="fs-section-title">Runs</h2><button class="fs-btn fs-btn-sm" type="button" data-act="run">${icon('play', 14)}Run now</button></div>
  <p class="fs-note is-error" data-k="msg" hidden></p>
  <div class="fs-graph-runs-grid">
    <div><div class="fs-list fs-graph-runlist" role="listbox" aria-label="Runs of this recipe"></div><p class="fs-note" data-k="none">No runs yet.</p></div>
    <div class="fs-graph-run">
      <div class="fs-empty is-compact" data-k="empty"><span class="fs-empty-icon">${icon('play', 18)}</span><span class="fs-empty-title">No run picked</span><span class="fs-empty-note">Pick a run to colour the steps and read its log, or press Run now.</span></div>
      <div class="fs-graph-run-body" hidden>
        <div class="fs-graph-run-head"><span class="fs-badge" data-k="state"></span><span class="fs-note" data-k="when"></span><span class="fs-graph-gap"></span><button class="fs-btn fs-btn-sm fs-btn-danger" type="button" data-act="cancel">Cancel the run</button></div>
        <div class="fs-graph-steps"></div>
        <div class="fs-graph-log-head"><span class="fs-graph-sub">Run log</span><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="copy">${icon('copy', 14)}Copy</button></div>
        <pre class="fs-graph-log fs-mono" tabindex="0" aria-label="Run log"></pre>
        <p class="fs-note is-error" data-k="logmsg" hidden></p>
      </div>
    </div>
  </div>
</section>`);
    this.list = q(this.root, '.fs-graph-runlist');
    this.empty = q(this.root, '[data-k="empty"]');
    this.msg = q(this.root, '[data-k="msg"]');
    this.detail = q(this.root, '.fs-graph-run-body');
    this.steps = q(this.root, '.fs-graph-steps');
    this.log = q(this.root, '.fs-graph-log');
    this.logMsg = q(this.root, '[data-k="logmsg"]');
    this.cancelBtn = q<HTMLButtonElement>(this.root, '[data-act="cancel"]');
    this.root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      if (act === 'run') { this.host.runNow(); return; }
      if (act === 'cancel') { void this.cancel(); return; }
      if (act === 'copy') { void copyText(this.log.textContent ?? '').then((ok) => this.host.ctx.toast(ok ? 'Log copied.' : 'The log could not be copied. Select it and copy by hand.', ok ? 'info' : 'error')); return; }
      if (act === 'retry') { const id = t.closest<HTMLElement>('[data-key]')?.dataset.key; if (id) void this.retry(id); return; }
      const row = t.closest<HTMLElement>('.fs-graph-runrow');
      if (row?.dataset.key) void this.pick(row.dataset.key);
    });
    this.list.addEventListener('keydown', (e) => {
      const rows = Array.from(this.list.children) as HTMLElement[];
      const at = rows.indexOf(document.activeElement as HTMLElement);
      if (e.key === 'Enter' || e.key === ' ') { const k = rows[at]?.dataset.key; if (k) { e.preventDefault(); void this.pick(k); } }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); rows[Math.max(0, Math.min(rows.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus(); }
    });
  }

  async load(): Promise<void> {
    const r = this.host.recipe();
    const tok = ++this.token;
    this.runs = [];
    this.selected = null;
    this.paintList();
    this.paintDetail();
    if (!r) return;
    try {
      const list = await recipesApi.runs(r.id, 50);
      if (tok !== this.token) return;
      this.runs = list;
      setHidden(this.msg, true);
      this.paintList();
    } catch (e) { setText(this.msg, errText(e, 'The runs could not be read. Reload to try again.')); setHidden(this.msg, false); }
  }

  onRun(run: Run): void {
    const r = this.host.recipe();
    if (!r || run.recipe_id !== r.id) return;
    const i = this.runs.findIndex((x) => x.id === run.id);
    if (i >= 0) this.runs[i] = run; else this.runs.unshift(run);
    this.paintList();
    if (this.selected?.id === run.id) {
      this.selected = run;
      this.paintDetail();
      this.queueLog();
    }
  }

  async pick(id: string, fresh?: Run): Promise<void> {
    try {
      const run = fresh ?? await recipesApi.oneRun(id);
      if (!this.runs.some((x) => x.id === run.id)) this.runs.unshift(run);
      this.selected = run;
      this.paintList();
      this.paintDetail();
      this.log.textContent = '';
      void this.readLog();
    } catch (e) { this.host.ctx.toast(errText(e, 'That run could not be read.'), 'error'); }
  }

  clear(): void { this.selected = null; this.paintList(); this.paintDetail(); }

  names(): void {
    this.paintList();
    const run = this.selected;
    if (run) setText(q(this.root, '[data-k="when"]'), `Started ${ago(run.started_at)}${run.finished_at ? `, took ${took(run.started_at, run.finished_at)}` : ''}${run.post_id ? ` · ${this.host.postTitle(run.post_id)}` : ''}`);
  }

  private queueLog(): void {
    window.clearTimeout(this.logTimer);
    this.logTimer = window.setTimeout(() => void this.readLog(), 250);
  }

  private async readLog(): Promise<void> {
    const run = this.selected;
    if (!run) return;
    try {
      const text = await recipesApi.log(run.id);
      if (this.selected?.id !== run.id) return;
      setText(this.log, text);
      setHidden(this.logMsg, true);
    } catch (e) { setText(this.logMsg, errText(e)); setHidden(this.logMsg, false); }
  }

  private async cancel(): Promise<void> {
    const run = this.selected;
    if (!run) return;
    setDisabled(this.cancelBtn, true);
    try { const r = await recipesApi.cancel(run.id); this.onRun(r); this.host.ctx.toast('The run was cancelled.'); } catch (e) { this.host.ctx.toast(errText(e), 'error'); } finally { this.paintDetail(); }
  }

  private async retry(stepId: string): Promise<void> {
    const run = this.selected;
    if (!run) return;
    const why = run.steps?.find((s) => s.step_id === stepId)?.error ?? '';
    if (/in case it went out|may have gone out/.test(why) && !(await this.host.ctx.confirm('Did you check the platform?', `${why} Retrying can post it a second time.`, 'I checked, retry', true))) return;
    try { const r = await recipesApi.retry(run.id, stepId); this.onRun(r); this.host.ctx.toast('The step is running again.'); } catch (e) { this.host.ctx.toast(errText(e), 'error'); }
  }

  private paintList(): void {
    patchList(this.list, this.runs, {
      key: (r) => r.id,
      create: () => el('<div class="fs-row fs-graph-runrow" tabindex="0" role="option"><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-badge"></span></span></div>'),
      update: () => undefined,
    });
    for (const n of Array.from(this.list.children) as HTMLElement[]) {
      const r = this.runs.find((x) => x.id === n.dataset.key);
      if (!r) continue;
      const trig = runTrigger(r);
      setText(q(n, '.fs-row-title'), r.post_id ? this.host.postTitle(r.post_id) : 'No post');
      setText(q(n, '.fs-row-sub'), `${ago(r.started_at)} · ${trig.kind === 'manual' ? 'started by hand' : trig.kind || 'trigger'}${r.finished_at ? ` · ${took(r.started_at, r.finished_at)}` : ''}`);
      const b = q(n, '.fs-badge');
      if (b.dataset.st !== (RUN_BADGE[r.status] ?? 'draft')) b.dataset.st = RUN_BADGE[r.status] ?? 'draft';
      setText(b, RUN_STATE[r.status] ?? r.status);
      const on = this.selected?.id === r.id;
      setClass(n, 'is-selected', on);
      if (n.getAttribute('aria-selected') !== String(on)) n.setAttribute('aria-selected', String(on));
    }
    setHidden(this.empty, !!this.selected);
    setHidden(q(this.root, '[data-k="none"]'), this.runs.length > 0);
  }

  private paintDetail(): void {
    const run = this.selected;
    setHidden(this.detail, !run);
    setHidden(this.empty, !!run);
    if (!run) { patchList(this.steps, [], { key: () => '', create: () => el('<div></div>'), update: () => undefined }); this.host.colour(null); return; }
    const b = q(this.root, '[data-k="state"]');
    b.dataset.st = RUN_BADGE[run.status] ?? 'draft';
    setText(b, RUN_STATE[run.status] ?? run.status);
    setText(q(this.root, '[data-k="when"]'), `Started ${ago(run.started_at)}${run.finished_at ? `, took ${took(run.started_at, run.finished_at)}` : ''}${run.post_id ? ` · ${this.host.postTitle(run.post_id)}` : ''}`);
    const live = run.status === 'running' || run.status === 'waiting';
    setHidden(this.cancelBtn, !live);
    setDisabled(this.cancelBtn, !live);
    const steps = [...(run.steps ?? [])].sort((a, c) => a.position - c.position);
    const recipe = this.host.recipe();
    this.host.colour(new Map(steps.map((s) => [s.step_id, s.status])));
    patchList(this.steps, steps, {
      key: (s) => s.step_id,
      create: () => el(`<div class="fs-graph-steprow"><div class="fs-graph-steprow-head"><span class="fs-dot"></span><span class="fs-graph-steprow-name"></span><span class="fs-badge"></span><span class="fs-note fs-mono" data-k="time"></span><span class="fs-graph-gap"></span><button class="fs-btn fs-btn-sm" type="button" data-act="retry">${icon('refresh', 14)}Retry this step</button></div><dl class="fs-kv fs-graph-io"><dt data-k="in">Input</dt><dd data-k="in"></dd><dt data-k="out">Output</dt><dd data-k="out"></dd><dt data-k="err">Error</dt><dd data-k="err" class="fs-graph-err"></dd></dl></div>`),
      update: () => undefined,
    });
    for (const s of steps) {
      const n = this.steps.querySelector<HTMLElement>(`[data-key="${CSS.escape(s.step_id)}"]`);
      if (!n) continue;
      const def = recipe?.graph.steps.find((x) => x.id === s.step_id);
      setText(q(n, '.fs-graph-steprow-name'), def?.name || s.step_id);
      const badge = q(n, '.fs-badge');
      const st = RUN_BADGE[s.status] ?? 'draft';
      if (badge.dataset.st !== st) badge.dataset.st = st;
      setText(badge, STEP_STATE[s.status] ?? s.status);
      const dot = q(n, '.fs-dot');
      for (const x of ['pending', 'running', 'done', 'failed', 'skipped']) setClass(dot, `fs-graph-st-${x}`, s.status === x);
      setText(q(n, '[data-k="time"]'), `${s.started_at ? took(s.started_at, s.finished_at) : ''}${s.attempts > 1 ? ` · ${s.attempts} tries` : ''}`);
      const parts: Array<[string, string]> = [['in', flat(s.input)], ['out', flat(s.output)], ['err', s.error]];
      for (const [k, v] of parts) {
        for (const x of Array.from(n.querySelectorAll<HTMLElement>(`[data-k="${k}"]`))) setHidden(x, !v);
        setText(q(n, `dd[data-k="${k}"]`), v);
      }
      const retry = q<HTMLButtonElement>(n, '[data-act="retry"]');
      setHidden(retry, s.status !== 'failed');
      setDisabled(retry, s.status !== 'failed' || live);
    }
  }
}
