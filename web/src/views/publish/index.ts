import './publish.css';
import { api } from '../../api/client';
import { ROUTES, type Job, type Post, type Topic } from '../../api/types';
import { el, q, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { View, ViewCommand, ViewContext } from '../../ui/frame/api';
import { focus, sentence } from '../posts/shared';
import { AccountsSection } from './accounts';
import { publishAll } from './actions';
import { act, load, nameOfPlatform, type Publication } from './data';
import { HandoffSection } from './handoff';
import { HistorySection } from './history';
import { watchLate } from './late';
import { ReadySection } from './ready';
import { Store } from './state';

type Tab = 'ready' | 'history' | 'accounts';

let store: Store | null = null;
let root: HTMLElement | null = null;
let ready: ReadySection | null = null;
let history: HistorySection | null = null;
let accounts: AccountsSection | null = null;
let hands: HandoffSection | null = null;
let visible = false;
let tab: Tab = 'ready';
let stale = false;
const seen = new Map<string, string>();

function ensureStore(c: ViewContext): Store {
  store ??= new Store(c);
  return store;
}

function setTab(t: Tab): void {
  if (!root) return;
  tab = t;
  for (const b of Array.from(root.querySelectorAll<HTMLButtonElement>('.fs-pub-tabs button'))) {
    const on = b.dataset.tab === t;
    if (b.getAttribute('aria-pressed') !== String(on)) b.setAttribute('aria-pressed', String(on));
  }
  if (ready) setHidden(ready.root, t !== 'ready');
  if (history) setHidden(history.root, t !== 'history');
  if (accounts) setHidden(accounts.root, t !== 'accounts');
}

function paintBanner(): void {
  if (!root || !store) return;
  const b = q(root, '.fs-pub-banner');
  setHidden(b, !store.dryRun);
  const sw = q<HTMLInputElement>(b, 'input');
  if (sw.checked !== store.dryRun) sw.checked = store.dryRun;
  setHidden(q(b, 'label'), !store.owner);
}

async function reloadAll(): Promise<void> {
  if (!store) return;
  stale = false;
  await Promise.all([store.loadAccounts(), store.loadSettings(), load.platforms().then((p) => accounts?.setSpecs(p)).catch(() => undefined), history?.reload()]);
  await ready?.reload();
  syncFromQueue();
  history?.paint();
  void syncDone();
}

function syncFromQueue(): void {
  if (!ready || !history || !hands) return;
  const posts = ready.posts();
  history.setPosts(posts.map((p) => ({ id: p.id, title: p.title })));
  for (const p of posts) for (const v of p.variants ?? []) if (v.status === 'published') hands.markDone(v.id);
}

async function syncDone(): Promise<void> {
  if (!hands || !ready) return;
  const want = new Set(hands.open().map((p) => p.post_id).filter((id) => !ready?.entry(id)));
  for (const id of want) {
    try { const p = await load.post(id); for (const v of p.variants ?? []) if (v.status === 'published') hands.markDone(v.id); } catch { continue; }
  }
}

function onPublication(p: Publication): void {
  if (!store) return;
  const before = seen.get(p.id);
  seen.set(p.id, p.state);
  store.putPub(p);
  ready?.later(p.post_id);
  if (before === p.state) return;
  const name = nameOfPlatform(p.platform);
  const c = store.ctx;
  if (p.state === 'published') {
    ready?.say(p.post_id, p.variant_id, p.dry_run ? (p.note || 'Dry run finished. Nothing was posted.') : `Posted to ${name}.`);
    if (!p.dry_run) c.toast(`Posted to ${name}.`, 'info', p.remote_url ? { label: 'Open', run: () => { window.open(p.remote_url, '_blank', 'noopener'); } } : undefined);
    else c.toast(`Dry run on ${name} finished. Nothing was posted.`);
    c.refreshNav();
  } else if (p.state === 'failed') {
    ready?.say(p.post_id, p.variant_id, p.error || `${name} did not take it.`, true);
    c.toast(p.error || `${name} did not take it.`, 'error');
  } else if (p.state === 'handoff') {
    ready?.say(p.post_id, p.variant_id, `Ready to post by hand on ${name}. Follow the steps at the top of this screen.`);
    c.toast(`Ready to post by hand on ${name}.`, 'info', { label: 'Show', run: () => c.go('publish') });
  } else if (p.state === 'pending') {
    ready?.say(p.post_id, p.variant_id, p.note || `${name} is still working on it. Use Check again under History.`);
  }
}

function onJob(j: Job): void {
  if (j.kind !== 'publish.variant' || (j.status !== 'done' && j.status !== 'failed')) return;
  let pid = '';
  try { pid = (JSON.parse(j.payload) as { post_id?: string }).post_id ?? ''; } catch { return; }
  if (!pid) return;
  void load.publications(pid).then((list) => { for (const p of list) if (p.job_id === j.id) onPublication(p); }).catch(() => undefined);
}

function openPostId(): string {
  if (focus.postId && (focus.view === 'posts' || focus.view === 'review')) return focus.postId;
  if (visible && ready?.focusId) return ready.focusId;
  return '';
}

async function countReady(): Promise<number> {
  const [a, s] = await Promise.all(['approved', 'scheduled'].map((st) => api.get<{ posts: Post[] }>(`${ROUTES.posts}?status=${st}&with=variants&limit=200`)));
  return [...(a?.posts ?? []), ...(s?.posts ?? [])].reduce((n, p) => n + (p.variants ?? []).filter((v) => v.status === 'ready').length, 0);
}

const needStore = (): Store | null => store;

const commands: ViewCommand[] = [
  { id: 'publish-now', label: 'Publish Now...', icon: 'publish', keys: ['Shift+Mod+U'], global: true, enabled: () => !!openPostId(), run: () => {
    const s = needStore();
    const id = openPostId();
    if (!s || !id) return;
    void publishAll(s, id);
  } },
  { id: 'publish-preview', label: 'Preview...', icon: 'eye', global: true, enabled: () => !!openPostId(), run: () => { const id = openPostId(); store?.ctx.go('publish', encodeURIComponent(id)); } },
  { id: 'publish-variant', label: 'Publish This Variant...', icon: 'send', global: true, enabled: () => !!openPostId(), run: () => { const id = openPostId(); store?.ctx.go('publish', encodeURIComponent(id)); store?.ctx.toast('Press Publish beside the text you want to send.'); } },
  { id: 'publish-schedule', label: 'Schedule...', icon: 'calendar', global: true, enabled: () => !!openPostId(), run: () => {
    const id = openPostId();
    if (store?.ctx.commands.get('post-schedule') && focus.view === 'posts') store.ctx.commands.run('post-schedule');
    else store?.ctx.go('posts', encodeURIComponent(id));
  } },
  { id: 'accounts-check', label: 'Check Accounts', icon: 'refresh', global: true, run: () => {
    store?.ctx.go('publish', 'accounts');
    window.setTimeout(() => void accounts?.checkAll(), 0);
  } },
  { id: 'publish-history', label: 'Publish History', icon: 'clock', global: true, run: () => { const id = openPostId(); store?.ctx.go('publish', id ? `history/${encodeURIComponent(id)}` : 'history'); } },
];

export const view: View = {
  id: 'publish',
  title: 'Publish',
  icon: 'publish',
  nav: { count: countReady },
  commands,
  setup(c) {
    watchLate(c, ensureStore(c));
    c.on<Publication>('publication' as Topic, (p) => { if (p?.id) onPublication(p); });
    c.on<Job>('job', (j) => { if (j?.id) onJob(j); });
    c.on<Post | { id?: string; deleted?: boolean }>('post', (d) => {
      const p = d as Post;
      if (!p?.id || !ready) return;
      if (!visible) { stale = true; return; }
      if ((d as { deleted?: boolean }).deleted) { void ready.reload(); return; }
      ready.later(p.id, p.status ? p : undefined);
      for (const v of p.variants ?? []) if (v.status === 'published') hands?.markDone(v.id);
    });
  },
  mount(host, c) {
    const s = ensureStore(c);
    root = el(`<div class="fs-page fs-pub">
  <div class="fs-page-head">
    <div><h1 class="fs-page-title">Publish</h1><p class="fs-page-sub">Check what each platform gets, then send it.</p></div>
    <div class="fs-page-actions"><button class="fs-btn" type="button" data-act="reload">${icon('refresh', 14)}Refresh</button></div>
  </div>
  <div class="fs-pub-banner" role="status" hidden>${icon('warn', 16)}<span class="fs-pub-banner-text"><strong>Dry run is on.</strong> Publish only tries each step. Nothing is posted anywhere until it is turned off.</span><label class="fs-pub-switch"><input class="fs-switch" type="checkbox">Dry run</label></div>
  <div class="fs-seg fs-pub-tabs" role="group" aria-label="Part of the Publish screen"><button type="button" data-tab="ready" aria-pressed="true">Ready to publish</button><button type="button" data-tab="history" aria-pressed="false">History</button><button type="button" data-tab="accounts" aria-pressed="false">Accounts</button></div>
  <div class="fs-pub-body"></div>
</div>`);
    host.append(root);
    const body = q(root, '.fs-pub-body');
    hands = new HandoffSection(s);
    ready = new ReadySection(s);
    history = new HistorySection(s);
    accounts = new AccountsSection(s);
    hands.titles = (id) => history?.title(id) ?? '';
    hands.onPosted = (p) => { ready?.say(p.post_id, p.variant_id, ''); ready?.later(p.post_id); c.refreshNav(); };
    body.append(hands.root, ready.root, history.root, accounts.root);
    s.on('settings', paintBanner);
    s.on('accounts', () => { history?.paint(); hands?.paint(); });
    root.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const tb = t.closest<HTMLButtonElement>('.fs-pub-tabs button');
      if (tb?.dataset.tab) { const id = tb.dataset.tab as Tab; c.go('publish', id === 'ready' ? '' : id); return; }
      if (t.closest('[data-act="reload"]')) void reloadAll();
    });
    q<HTMLInputElement>(root, '.fs-pub-banner input').addEventListener('change', (e) => {
      const on = (e.target as HTMLInputElement).checked;
      void act.dryRunSetting(on).then(() => {
        s.dryRun = on;
        paintBanner();
        c.toast(on ? 'Dry run is on. Nothing is posted.' : 'Dry run is off. Publish now posts for real.');
        void ready?.reload();
      }).catch((x: unknown) => { paintBanner(); c.toast(`The setting did not change. ${sentence(x)}`, 'error'); });
    });
    setTab('ready');
    void reloadAll();
  },
  show(rest) {
    visible = true;
    const parts = rest.split('/').filter(Boolean).map(decodeURIComponent);
    if (parts[0] === 'accounts') { setTab('accounts'); if (parts[1]) accounts?.focusPlatform(parts[1]); }
    else if (parts[0] === 'history') { setTab('history'); history?.show(parts[1] ?? ''); }
    else { setTab('ready'); if (parts[0]) ready?.reveal(parts[0]); }
    store?.ctx.setTitle('Publish');
    if (stale) void reloadAll();
    else { void store?.loadSettings(); void store?.loadAccounts(); }
    store?.ctx.refreshChrome();
  },
  hide() { visible = false; },
  reload() { void reloadAll(); },
};
