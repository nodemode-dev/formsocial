import { api } from '../../api/client';
import { ROUTES, type ImportReport, type Post } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { desktopShell, el, patchList, q, setClass, setHidden, setText } from '../../ui/kit/dom';
import { on } from '../../api/client';
import { fillOptions } from './library';
import { ago, apps, sentence, summary } from './shared';

function sourceLine(s: Source): string {
  if (s.missing) return 'Not found: it was moved, renamed or is on a drive that is not connected.';
  if (s.error) return `Last sync failed: ${s.error}`;
  const r = s.report;
  const bits = r ? [r.posts && `${r.posts} posts`, r.assets && `${r.assets} clips and pictures`, r.scripts && `${r.scripts} scripts`, r.variants && `${r.variants} variants`].filter(Boolean).join(', ') : '';
  const when = s.synced_at ? `Synced ${ago(s.synced_at)}` : 'Not synced yet';
  return `${when}${bits ? `: ${bits}` : ''}${s.auto ? '' : '. Not kept in sync'}`;
}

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
    void summary().then((sum) => {
      const dl = q(this.body, 'datalist');
      dl.replaceChildren(...sum.series.map((x) => x.series).filter(Boolean).map((s) => { const o = document.createElement('option'); o.value = s; return o; }));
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
  { id: 'social-folder', title: 'Social posts folder', note: 'The folder of post folders with clips and caption files. Connect this one first.', placeholder: '/Users/you/Social/1-SOCIAL-POSTS', pick: 'folder', exts: [] as string[] },
  { id: 'vo-scripts', title: 'Voice-over scripts', note: 'The VO_SCRIPTS.md file. Scripts are matched to the posts by their clips.', placeholder: '/Users/you/Social/VO_SCRIPTS.md', pick: 'file', exts: ['md', 'markdown', 'txt'] },
  { id: 'post-kit', title: 'X post kit', note: 'The post kit HTML file. Each post in it becomes an X variant.', placeholder: '/Users/you/Social/post-kit.html', pick: 'file', exts: ['html', 'htm'] },
] as const;

interface Source { id: string; kind: string; path: string; auto: boolean; synced_at: number; report: ImportReport | null; error: string; missing: boolean; removed?: boolean }

const KIND_TITLE: Record<string, string> = Object.fromEntries(IMPORTERS.map((i) => [i.id, i.title]));

export class ImportDialog extends Dialog {
  private readonly report = el(`<div class="fs-posts-report" hidden><dl class="fs-kv"></dl><div data-k="lists"></div></div>`);
  private readonly status = el('<p class="fs-note" role="status"></p>');
  private readonly connected = el('<section class="fs-posts-src" hidden><h3 class="fs-posts-report-head">Connected</h3><ul class="fs-posts-src-list"></ul></section>');
  private readonly sources = new Map<string, Source>();
  private stopLive: (() => void) | null = null;
  private readonly app = !!desktopShell();
  onDone: () => void = () => undefined;

  constructor() {
    super('Import and connect', 680);
    this.body.append(this.connected);
    for (const imp of IMPORTERS) {
      const row = el(`<div class="fs-posts-imp"><label class="fs-field is-stack"><span></span><span class="fs-posts-imp-line"><input class="fs-input is-mono" type="text" spellcheck="false"><button class="fs-btn" type="button" data-act="choose" hidden>Choose...</button><button class="fs-btn" type="button" data-act="go">Connect</button></span></label><p class="fs-note"></p><label class="fs-posts-imp-sync"><input class="fs-switch" type="checkbox" checked><span>Keep it in sync: check for changes every 30 seconds and import them</span></label></div>`);
      setText(q(row, '.fs-field > span'), imp.title);
      setText(q(row, 'p.fs-note'), imp.note);
      const input = q<HTMLInputElement>(row, 'input.fs-input');
      input.placeholder = imp.placeholder;
      const go = q<HTMLButtonElement>(row, '[data-act="go"]');
      const keep = q<HTMLInputElement>(row, 'input.fs-switch');
      keep.addEventListener('change', () => setText(go, keep.checked ? 'Connect' : 'Import once'));
      const choose = q<HTMLButtonElement>(row, '[data-act="choose"]');
      setHidden(choose, !this.app);
      choose.addEventListener('click', () => void this.choose(imp, input, go));
      const run = (): void => void this.run(imp.id, imp.title, input, go, keep.checked);
      go.addEventListener('click', run);
      input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); run(); } });
      this.body.append(row);
    }
    setText(this.status, this.app ? 'Choose a folder or a file on this Mac. A connected one is imported now and again whenever its files change.' : 'Paths are read on the computer that runs FormSocial, not on this browser.');
    this.body.append(this.status, this.report);
    this.button('Close', 'primary', () => this.close());
    this.onClose = () => { this.stopLive?.(); this.stopLive = null; };
  }

  show(): void {
    this.open();
    this.stopLive ??= on<Source>('source', (s) => { if (s.removed) this.sources.delete(s.id); else this.sources.set(s.id, s); this.paintSources(); });
    void api.get<{ sources: Source[] }>(`${ROUTES.importer}/sources`).then((r) => {
      this.sources.clear();
      for (const s of r.sources) this.sources.set(s.id, s);
      this.paintSources();
    }).catch(() => undefined);
  }

  private async choose(imp: (typeof IMPORTERS)[number], input: HTMLInputElement, go: HTMLButtonElement): Promise<void> {
    const shell = desktopShell();
    if (!shell) return;
    const title = `Choose the ${imp.title.toLowerCase()}`;
    const path = imp.pick === 'folder'
      ? await shell.invoke<string | null>('choose_folder', { title }).catch(() => null)
      : await shell.invoke<string | null>('choose_file', { title, kind: imp.title, extensions: [...imp.exts] }).catch(() => null);
    if (!path) return;
    input.value = path;
    go.focus();
  }

  private paintSources(): void {
    const list = [...this.sources.values()];
    setHidden(this.connected, list.length === 0);
    patchList(q(this.connected, 'ul'), list, {
      key: (s) => s.id,
      create: (s) => {
        const li = el(`<li class="fs-posts-src-item"><div class="fs-posts-src-text"><span class="fs-posts-src-kind"></span><span class="fs-posts-src-path"></span><span class="fs-posts-src-state"></span></div><label class="fs-posts-src-auto" title="Keep it in sync"><input class="fs-switch" type="checkbox" aria-label="Keep it in sync"></label><button class="fs-btn" type="button" data-act="sync">Sync now</button><button class="fs-btn" type="button" data-act="drop">Disconnect</button></li>`);
        q<HTMLInputElement>(li, '.fs-switch').addEventListener('change', (e) => void this.setAuto(s.id, (e.target as HTMLInputElement).checked));
        q(li, '[data-act="sync"]').addEventListener('click', (e) => void this.sync(s.id, e.currentTarget as HTMLButtonElement));
        q(li, '[data-act="drop"]').addEventListener('click', () => void this.drop(s.id));
        return li;
      },
      update: (li, s) => {
        setText(q(li, '.fs-posts-src-kind'), KIND_TITLE[s.kind] ?? s.kind);
        const path = q(li, '.fs-posts-src-path');
        setText(path, s.path);
        if (path.title !== s.path) path.title = s.path;
        const state = q(li, '.fs-posts-src-state');
        setText(state, sourceLine(s));
        setClass(state, 'is-error', s.missing || !!s.error);
        const sw = q<HTMLInputElement>(li, '.fs-switch');
        if (sw.checked !== s.auto) sw.checked = s.auto;
      },
    });
  }

  private async setAuto(id: string, auto: boolean): Promise<void> {
    try { this.sources.set(id, await api.patch<Source>(`${ROUTES.importer}/sources/${encodeURIComponent(id)}`, { auto })); }
    catch (e) { setText(this.status, sentence(e)); setClass(this.status, 'is-error', true); }
    this.paintSources();
  }

  private async sync(id: string, btn: HTMLButtonElement): Promise<void> {
    setClass(btn, 'is-busy', true);
    btn.disabled = true;
    try {
      const s = await api.post<Source>(`${ROUTES.importer}/sources/${encodeURIComponent(id)}/sync`);
      this.sources.set(id, s);
      if (s.report) this.paint(s.report);
      this.onDone();
    } catch (e) { setText(this.status, sentence(e)); setClass(this.status, 'is-error', true); }
    finally { setClass(btn, 'is-busy', false); btn.disabled = false; this.paintSources(); }
  }

  private async drop(id: string): Promise<void> {
    try {
      await api.del(`${ROUTES.importer}/sources/${encodeURIComponent(id)}`);
      this.sources.delete(id);
      setClass(this.status, 'is-error', false);
      setText(this.status, 'Disconnected. The posts it brought in stay.');
    } catch (e) { setText(this.status, sentence(e)); setClass(this.status, 'is-error', true); }
    this.paintSources();
  }

  private async run(id: string, title: string, input: HTMLInputElement, btn: HTMLButtonElement, keep: boolean): Promise<void> {
    const path = input.value.trim();
    if (!path) { setText(this.status, this.app ? 'Press Choose... to pick it on this Mac first.' : 'Type the full path of the file or folder on the server first.'); setClass(this.status, 'is-error', true); input.focus(); return; }
    for (const b of Array.from(this.body.querySelectorAll<HTMLButtonElement>('button'))) b.disabled = true;
    setClass(btn, 'is-busy', true);
    setClass(this.status, 'is-error', false);
    setText(this.status, `Importing the ${title.toLowerCase()}. Big folders take a minute.`);
    try {
      let r: ImportReport;
      if (keep) {
        const s = await api.post<Source>(`${ROUTES.importer}/sources`, { kind: id, path, auto: true });
        this.sources.set(s.id, s);
        this.paintSources();
        if (s.error) throw new Error(s.error);
        r = s.report ?? { apps: 0, posts: 0, variants: 0, assets: 0, scripts: 0, beats: 0, skipped: [], warnings: [] };
        setText(this.status, `${title} connected and imported. Changes to it are imported on their own.`);
        input.value = '';
      } else {
        r = await api.post<ImportReport>(`${ROUTES.importer}/${id}`, { path });
        setText(this.status, `${title} imported.`);
      }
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
