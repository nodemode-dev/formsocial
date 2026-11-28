import { api } from '../../api/client';
import { ROUTES, type ImportReport, type Post } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setClass, setHidden, setText } from '../../ui/kit/dom';
import { fillOptions } from './library';
import { allPosts, apps, sentence } from './shared';

export class NewPostDialog extends Dialog {
  private readonly title = el<HTMLInputElement>('<input class="fs-input" type="text" placeholder="What the post is about">');
  private readonly app = el<HTMLSelectElement>('<select aria-label="App"><option value="">No app</option></select>');
  private readonly series = el<HTMLInputElement>('<input class="fs-input" type="text" list="fs-posts-new-series" placeholder="No series" spellcheck="false">');
  private readonly msg = el('<p class="fs-note is-error" role="alert" hidden></p>');
  private readonly ok: HTMLButtonElement;
  private done: ((p: Post | null) => void) | null = null;

  constructor() {
    super('New post', 460);
    this.field('Title', this.title);
    this.field('App', this.app);
    this.field('Series', this.series);
    this.body.append(el('<datalist id="fs-posts-new-series"></datalist>'), this.msg);
    enhanceSelect(this.app, { search: 'Find an app' });
    this.button('Cancel', 'ghost', () => this.close());
    this.ok = this.button('Create post', 'primary', () => void this.create());
    this.title.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); void this.create(); } });
    this.onClose = () => { const d = this.done; this.done = null; d?.(null); };
  }

  ask(): Promise<Post | null> {
    this.title.value = '';
    this.series.value = '';
    setHidden(this.msg, true);
    void apps().then((list) => fillOptions(this.app, 'No app', list.map((a) => ({ v: a.id, t: a.name }))));
    void allPosts().then((ps) => {
      const dl = q(this.body, 'datalist');
      dl.replaceChildren(...[...new Set(ps.map((p) => p.series).filter(Boolean))].sort().map((s) => { const o = document.createElement('option'); o.value = s; return o; }));
    }).catch(() => undefined);
    this.open(this.title);
    return new Promise((r) => { this.done = r; });
  }

  private async create(): Promise<void> {
    const title = this.title.value.trim();
    if (!title) { setText(this.msg, 'Give the post a title first.'); setHidden(this.msg, false); this.title.focus(); return; }
    setClass(this.ok, 'is-busy', true);
    try {
      const p = await api.post<Post>(ROUTES.posts, { title, app_id: this.app.value, series: this.series.value.trim(), caption: '', publish_at: 0 });
      const d = this.done;
      this.done = null;
      this.close();
      d?.(p);
    } catch (e) {
      setText(this.msg, `The post was not created. ${sentence(e)}`);
      setHidden(this.msg, false);
    } finally { setClass(this.ok, 'is-busy', false); }
  }
}

const IMPORTERS = [
  { id: 'social-folder', title: 'Social posts folder', note: 'The folder of post folders with clips and caption files. Run this one first.', placeholder: '/path/to/1-SOCIAL-POSTS' },
  { id: 'vo-scripts', title: 'Voice-over scripts', note: 'The VO_SCRIPTS.md file. Scripts are matched to the posts by their clips.', placeholder: '/path/to/VO_SCRIPTS.md' },
  { id: 'post-kit', title: 'X post kit', note: 'The post kit HTML file. Each post in it becomes an X variant.', placeholder: '/path/to/post-kit.html' },
] as const;

export class ImportDialog extends Dialog {
  private readonly report = el(`<div class="fs-posts-report" hidden><dl class="fs-kv"></dl><div data-k="lists"></div></div>`);
  private readonly status = el('<p class="fs-note" role="status">Paths are read on the computer that runs FormSocial, not on this browser.</p>');
  onDone: () => void = () => undefined;

  constructor() {
    super('Import', 620);
    for (const imp of IMPORTERS) {
      const row = el(`<div class="fs-posts-imp"><label class="fs-field is-stack"><span></span><span class="fs-posts-imp-line"><input class="fs-input is-mono" type="text" spellcheck="false"><button class="fs-btn" type="button">Import</button></span></label><p class="fs-note"></p></div>`);
      setText(q(row, '.fs-field > span'), imp.title);
      setText(q(row, 'p.fs-note'), imp.note);
      const input = q<HTMLInputElement>(row, 'input');
      input.placeholder = imp.placeholder;
      const btn = q<HTMLButtonElement>(row, 'button');
      const run = (): void => void this.run(imp.id, imp.title, input, btn);
      btn.addEventListener('click', run);
      input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); run(); } });
      this.body.append(row);
    }
    this.body.append(this.status, this.report);
    this.button('Close', 'primary', () => this.close());
  }

  show(): void { this.open(); }

  private async run(id: string, title: string, input: HTMLInputElement, btn: HTMLButtonElement): Promise<void> {
    const path = input.value.trim();
    if (!path) { setText(this.status, 'Type the full path of the file or folder on the server first.'); setClass(this.status, 'is-error', true); input.focus(); return; }
    for (const b of Array.from(this.body.querySelectorAll<HTMLButtonElement>('button'))) b.disabled = true;
    setClass(btn, 'is-busy', true);
    setClass(this.status, 'is-error', false);
    setText(this.status, `Importing the ${title.toLowerCase()}. Big folders take a minute.`);
    try {
      const r = await api.post<ImportReport>(`${ROUTES.importer}/${id}`, { path });
      setText(this.status, `${title} imported.`);
      this.paint(r);
      this.onDone();
    } catch (e) {
      setText(this.status, `${title} was not imported. ${sentence(e)}`);
      setClass(this.status, 'is-error', true);
    } finally {
      for (const b of Array.from(this.body.querySelectorAll<HTMLButtonElement>('button'))) b.disabled = false;
      setClass(btn, 'is-busy', false);
    }
  }

  private paint(r: ImportReport): void {
    const rows: Array<[string, string]> = [['Apps', String(r.apps)], ['Posts', String(r.posts)], ['Variants', String(r.variants)], ['Clips and pictures', String(r.assets)], ['Scripts', String(r.scripts)], ['Beats', String(r.beats)]];
    const kv = q(this.report, 'dl');
    kv.replaceChildren(...rows.flatMap(([k, v]) => { const dt = document.createElement('dt'); dt.textContent = k; const dd = document.createElement('dd'); dd.textContent = v; return [dt, dd]; }));
    const lists = [{ k: 'skipped', t: 'Skipped', items: r.skipped }, { k: 'warnings', t: 'Warnings', items: r.warnings }].filter((x) => x.items.length);
    patchList(q(this.report, '[data-k="lists"]'), lists, {
      key: (x) => x.k,
      create: () => el('<div class="fs-posts-report-list"><h3 class="fs-posts-report-head"></h3><ul></ul></div>'),
      update: () => undefined,
    });
    for (const x of lists) {
      const n = q(this.report, `[data-key="${x.k}"]`);
      setText(q(n, 'h3'), `${x.t} (${x.items.length})`);
      q(n, 'ul').replaceChildren(...x.items.map((t) => { const li = document.createElement('li'); li.textContent = t; return li; }));
    }
    setHidden(this.report, false);
  }
}
