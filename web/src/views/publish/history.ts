import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setHidden, setText, setTitle, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { PLATFORM_ICON, ago, emptyHtml, sentence } from '../posts/shared';
import { fillOptions } from '../posts/library';
import { PUB_LABEL, PUB_ST, load, nameOfPlatform, type Publication } from './data';
import type { Store } from './state';

const MAX = 60;

export class HistorySection {
  readonly root: HTMLElement;
  private readonly rows: HTMLElement;
  private readonly sel: HTMLSelectElement;
  private readonly err: HTMLElement;
  private titles = new Map<string, string>();
  private msgs = new Map<string, { text: string; error: boolean }>();
  private loaded = false;
  postId = '';

  constructor(private readonly s: Store) {
    this.root = el(`<section class="fs-section fs-pub-history" aria-label="History">
  <div class="fs-section-head"><h2 class="fs-section-title">History</h2><span class="fs-note" data-k="sub">&nbsp;</span>
    <div class="fs-section-tools"><select class="fs-pub-hist-sel" aria-label="Which post"><option value="">All recent</option></select></div></div>
  <p class="fs-note is-error" role="alert" data-k="err" hidden></p>
  <div class="fs-list fs-pub-hist-rows">${[1, 2, 3].map((i) => `<div class="fs-row is-skeleton" data-key="__s${i}"><span class="fs-row-main"><span class="fs-row-title">&nbsp;</span><span class="fs-row-sub">&nbsp;</span></span></div>`).join('')}</div>
  ${emptyHtml('clock', 'Nothing published yet', 'Each publish, dry run and hand-off shows here as it happens.')}
</section>`);
    this.rows = q(this.root, '.fs-pub-hist-rows');
    this.err = q(this.root, '[data-k="err"]');
    this.sel = q<HTMLSelectElement>(this.root, 'select');
    enhanceSelect(this.sel, { search: 'Find a post' });
    this.sel.addEventListener('change', () => { this.postId = this.sel.value; void this.reload(); });
    this.rows.addEventListener('click', (e) => this.click(e));
    s.on('pubs', () => this.paint());
  }

  title(id: string): string { return this.titles.get(id) ?? ''; }

  setPosts(list: Array<{ id: string; title: string }>): void {
    for (const p of list) this.titles.set(p.id, p.title || 'Untitled post');
    fillOptions(this.sel, 'All recent', [...this.titles.entries()].map(([v, t]) => ({ v, t })));
    setValue(this.sel, this.postId);
  }

  show(postId: string): void {
    if (postId !== this.postId || !this.loaded) { this.postId = postId; setValue(this.sel, postId); void this.reload(); }
  }

  async reload(): Promise<void> {
    try {
      let ids: string[];
      if (this.postId) ids = [this.postId];
      else {
        const recent = await load.recent(10).catch(() => []);
        this.setPosts(recent.map((p) => ({ id: p.id, title: p.title })));
        ids = [...this.titles.keys()].slice(0, 24);
      }
      const lists = await Promise.all(ids.map((id) => load.publications(id)));
      this.s.putPubs(lists.flat());
      setHidden(this.err, true);
    } catch (e) {
      setText(this.err, `The history did not load. ${sentence(e)}`);
      setHidden(this.err, false);
    }
    this.loaded = true;
    this.paint();
  }

  paint(): void {
    if (!this.loaded) return;
    const all = [...this.s.pubs.values()].filter((p) => !this.postId || p.post_id === this.postId).sort((a, b) => b.created_at - a.created_at).slice(0, MAX);
    for (const p of all) if (!this.titles.has(p.post_id)) { this.titles.set(p.post_id, ''); void load.post(p.post_id).then((x) => { this.setPosts([{ id: x.id, title: x.title }]); this.paint(); }).catch(() => undefined); }
    patchList(this.rows, all, {
      key: (p) => p.id,
      create: (p) => { const n = this.row(); this.paintRow(n, p); return n; },
      update: (n, p) => this.paintRow(n, p),
    });
    setHidden(q(this.root, ':scope > .fs-empty'), all.length > 0);
    setText(q(this.root, '[data-k="sub"]'), all.length ? `${all.length} ${all.length === 1 ? 'entry' : 'entries'}, newest first` : ' ');
  }

  private row(): HTMLElement {
    return el(`<div class="fs-row fs-pub-hist">
  <span class="fs-row-icon"><span class="fs-format" data-k="tag"></span></span>
  <span class="fs-row-main"><span class="fs-row-title" data-k="title"></span><span class="fs-row-sub" data-k="sub"></span><span class="fs-pub-hist-out" data-k="out"></span></span>
  <span class="fs-row-meta"><span class="fs-format" data-k="dry" hidden>DRY RUN</span><span class="fs-badge" data-k="st"></span><span class="fs-mono" data-k="when"></span>
    <button class="fs-btn fs-btn-sm" type="button" data-act="again" hidden>${icon('refresh', 14)}Check again</button></span>
</div>`);
  }

  private paintRow(n: HTMLElement, p: Publication): void {
    n.dataset.pub = p.id;
    const name = nameOfPlatform(p.platform);
    setText(q(n, '[data-k="tag"]'), PLATFORM_ICON[p.platform] ?? p.platform.toUpperCase());
    const acct = this.s.account(p.account_id);
    setText(q(n, '[data-k="title"]'), `${name}${acct?.handle ? ` as ${acct.handle}` : ''}`);
    setText(q(n, '[data-k="sub"]'), this.titles.get(p.post_id) || ' ');
    const out = q(n, '[data-k="out"]');
    const m = this.msgs.get(p.id);
    const text = m?.text || (p.state === 'failed' ? p.error || p.note || 'It failed without a reason.' : p.note);
    const link = p.state === 'published' && p.remote_url ? p.remote_url : '';
    const key = `${link}|${text}|${m?.error ? 1 : 0}|${p.state}`;
    if (out.dataset.v !== key) {
      out.dataset.v = key;
      out.replaceChildren();
      if (link) { const a = el<HTMLAnchorElement>('<a class="fs-link" target="_blank" rel="noopener noreferrer"></a>'); a.href = link; setText(a, link); out.append(a); }
      if (text) { const t = el(`<span class="fs-note${p.state === 'failed' || m?.error ? ' is-error' : ''}"></span>`); setText(t, text); out.append(t); }
    }
    setHidden(q(n, '[data-k="dry"]'), !p.dry_run);
    const st = q(n, '[data-k="st"]');
    const code = PUB_ST[p.state] ?? 'draft';
    if (st.dataset.st !== code) st.dataset.st = code;
    setText(st, PUB_LABEL[p.state] ?? p.state);
    const w = q(n, '[data-k="when"]');
    const at = p.finished_at || p.created_at;
    setText(w, ago(at));
    setTitle(w, new Date(at).toLocaleString());
    const again = q<HTMLButtonElement>(n, '[data-act="again"]');
    setHidden(again, !(p.state === 'pending' && (p.platform === 'instagram' || p.platform === 'threads')));
    again.setAttribute('aria-label', `Check the ${name} post again`);
  }

  private click(e: MouseEvent): void {
    const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-act="again"]');
    const id = b?.closest<HTMLElement>('[data-pub]')?.dataset.pub;
    if (!b || !id) return;
    b.disabled = true;
    void load.publication(id).then((p) => {
      this.msgs.set(id, { text: p.state === 'pending' ? `${nameOfPlatform(p.platform)} is still working on it. Check again in a few minutes.` : '', error: false });
      if (!this.msgs.get(id)?.text) this.msgs.delete(id);
      this.s.putPub(p);
    }).catch((x: unknown) => { this.msgs.set(id, { text: `The check did not run. ${sentence(x)}`, error: true }); this.paint(); }).finally(() => { b.disabled = false; });
  }
}
