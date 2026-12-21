import { acceptIncoming, markForm } from '../../android';
import { api, on } from '../../api/client';
import { ROUTES, type Principal } from '../../api/types';
import { brandMark } from '../kit/brand';
import { Commands, comboOf } from '../kit/commands';
import { anyDialogOpen, confirmAction, promptText } from '../kit/dialogs';
import { delayedIndicator, desktopShell, el, mountOnce, q, revealApp, setClass, setDisabled, setHidden, setStyleVar, setText, setTitle, type Disposer } from '../kit/dom';
import { icon } from '../kit/icons';
import { MenuBar, PopupMenu, type MenuItem } from '../kit/menu';
import { TabStrip } from '../kit/tabs';
import { applyTheme } from '../kit/themes';
import { toast } from '../kit/toast';
import { scaleChord } from '../kit/ui-scale';
import { syncUiSettings } from '../kit/ui-settings';
import type { OpenTab, StartOptions, View, ViewContext } from './api';
import { noticeEntry } from './desktop-entry';
import { homeView } from './home';
import { ACCOUNT_MENU, NATIVE_COMBOS, PUBLISH_MORE, fallbackLabel, frameCommands, menuDefs, registerMissing, type FrameActions } from './menus';
import { mountCaption } from './caption';
import { syncNativeMenus } from './native-menu';
import { AboutDialog, Palette, ShortcutsDialog } from './palette';
import { OPEN_KEY, Prefs, about } from './prefs';
import { startScreen, type AuthState } from './start';

const LAST_KEY = 'formsocial.last';
const TABS_KEY = 'formsocial.tabs';
const LAYOUT_KEY = 'formsocial.layout';
const NAV_MIN = 180, NAV_MAX = 420, NAV_DEFAULT = 232, NAV_COLLAPSE = 120;

interface Slot { view: View; section: HTMLElement; insp: HTMLElement | null; item: HTMLElement | null; badge: HTMLElement | null; mounted: boolean; inspMounted: boolean }
interface Layout { nav: number; insp: number; navHidden: boolean; mini: boolean; inspHidden: boolean }

const store = {
  get<T>(key: string, fallback: T): T { try { const raw = localStorage.getItem(key); return raw ? (JSON.parse(raw) as T) : fallback; } catch { return fallback; } },
  set(key: string, value: unknown): void { try { localStorage.setItem(key, JSON.stringify(value)); } catch { return; } },
};

const initials = (name: string): string => name.trim().split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join('') || '?';

export async function startApp(root: HTMLElement, views: View[], opts: StartOptions = {}): Promise<void> {
  applyTheme();
  let state: AuthState | null = null;
  try { state = await api.get<AuthState>(ROUTES.auth + '/state'); } catch { state = null; }
  let user = state?.user ?? null;
  if (!user) {
    const version = (await about()).version ?? '';
    const waiting = startScreen(root, state, version);
    revealApp();
    user = await waiting;
  }
  mountShell(root, [homeView(), ...views.filter((v) => v.id !== 'home')], user, opts);
  revealApp();
  void syncUiSettings();
  noticeEntry();
}

function mountShell(root: HTMLElement, views: View[], user: Principal, opts: StartOptions): void {
  const commands = new Commands();
  (window as unknown as { __formsocialRun?: (id: string) => boolean }).__formsocialRun = (id: string) => commands.run(id);
  const layout: Layout = { nav: 232, insp: 308, navHidden: false, mini: false, inspHidden: false, ...store.get<Partial<Layout>>(LAYOUT_KEY, {}) };
  const tool = (cmd: string, ic: string, label: string, cls = 'fs-tt-btn'): string => `<button class="${cls}" type="button" data-cmd="${cmd}" aria-label="${label}" title="${label}">${icon(ic, 16)}</button>`;

  mountOnce(root, `<div class="fs-app">
  <header class="fs-titlebar">
    <div class="fs-brand" role="button" tabindex="0" data-cmd="home" title="Home" aria-label="FormSocial: go to Home">${brandMark(20)}<span class="fs-brand-name">FormSocial</span></div>
    <nav class="fs-menubar" aria-label="Main menu"></nav>
    <div class="fs-doc-title" aria-live="polite"></div>
    <div class="fs-title-tools">
      ${tool('undo', 'undo', 'Undo', 'fs-icon-btn')}${tool('redo', 'redo', 'Redo', 'fs-icon-btn')}
      <span class="fs-sep"></span>
      ${tool('command-palette', 'commandPalette', 'Find a command')}${tool('agent-chat', 'chat', 'Chat with an agent')}${tool('toggle-dock', 'terminal', 'Terminal and agents')}
      <button class="fs-tt-btn" type="button" data-act="bell" aria-label="Reviews waiting" title="Reviews waiting">${icon('bell', 16)}<span class="fs-tt-dot"></span></button>
      <button class="fs-tt-btn" type="button" data-cmd="preferences" data-prefs-open aria-haspopup="dialog" aria-expanded="false" aria-label="Settings" title="Settings">${icon('settings', 16)}</button>
      <button class="fs-tt-btn fs-tt-more" type="button" aria-haspopup="menu" aria-expanded="false" aria-label="More tools" title="More tools">${icon('more', 16)}</button>
      <span class="fs-sep"></span>
      <button class="fs-share-btn" type="button" data-cmd="post-request-review">${icon('review', 14)}<span>Request review</span></button>
      <div class="fs-cta"><button class="fs-cta-main" type="button" data-cmd="publish-now">${icon('publish', 14)}<span>Publish</span></button><button class="fs-cta-more" type="button" aria-haspopup="menu" aria-expanded="false" aria-label="More ways to publish" title="More ways to publish">${icon('chevronDown', 12)}</button></div>
      <button class="fs-avatar" type="button" aria-haspopup="menu" data-act="account"></button>
    </div>
  </header>
  <div class="fs-tabs"></div>
  <div class="fs-main">
    <nav class="fs-nav" aria-label="Sections"><div class="fs-nav-brand">${brandMark(26)}<span class="fs-nav-brand-name">FormSocial</span><span class="fs-nav-brand-by" translate="no">by nodemode.ai</span></div><div class="fs-nav-scroll"></div><div class="fs-nav-foot"></div></nav>
    <div class="fs-resizer" data-edge="nav" role="separator" aria-orientation="vertical" aria-label="Resize the side panel" tabindex="0" aria-valuemin="${NAV_MIN}" aria-valuemax="${NAV_MAX}" aria-valuenow="${layout.nav}" title="Drag to resize, double-click to reset"></div>
    <main class="fs-stage"></main>
    <div class="fs-resizer" data-edge="inspector" role="separator" aria-orientation="vertical" aria-label="Resize the inspector" tabindex="0"></div>
    <aside class="fs-inspector" aria-label="Inspector"></aside>
    <button class="fs-nav-fold" type="button" data-cmd="toggle-nav" aria-label="Hide the side panel" title="Hide the side panel">${icon('chevronLeft', 14)}</button>
  </div>
  <div id="dock-slot" class="fs-dock-slot"></div>
  <footer class="fs-status">
    <div class="fs-status-left">
      <span class="fs-st fs-st-conn" role="status"><span class="fs-st-dot is-ok"></span><span class="fs-st-conn-text">Connected</span></span>
      <span class="fs-st fs-st-busy fs-pending" aria-live="polite">${icon('refresh', 12).replace('class="icon"', 'class="icon spin"')}<span class="fs-st-busy-text"></span></span>
      <span class="fs-st-hint" aria-live="polite"></span>
    </div>
    <div class="fs-status-right">
      <button class="fs-st fs-st-credits" type="button" data-cmd="elevenlabs-credits"></button>
      <span class="fs-st fs-st-user"></span>
    </div>
  </footer>
</div>`);

  const app = q(root, '.fs-app');
  const main = q(app, '.fs-main');
  const stage = q(app, '.fs-stage');
  const inspector = q(app, '.fs-inspector');
  const navScroll = q(app, '.fs-nav-scroll');
  const navFoot = q(app, '.fs-nav-foot');
  const docTitle = q(app, '.fs-doc-title');
  const hint = q(app, '.fs-st-hint');
  const busy = q(app, '.fs-st-busy');
  const busyText = q(app, '.fs-st-busy-text');
  const conn = q(app, '.fs-st-conn');
  const credits = q<HTMLButtonElement>(app, '.fs-st-credits');
  const bell = q<HTMLButtonElement>(app, '[data-act="bell"]');
  const avatar = q<HTMLButtonElement>(app, '.fs-avatar');
  const ctaMore = q<HTMLButtonElement>(app, '.fs-cta-more');
  setText(avatar, initials(user.name));
  setTitle(avatar, `${user.name} (${user.role === 'owner' ? 'owner' : 'member'})`);
  avatar.setAttribute('aria-label', `Account: ${user.name}`);
  setText(q(app, '.fs-st-user'), user.name);

  const slots = new Map<string, Slot>();
  let current: Slot | null = null;
  let currentRest = '';
  let tabs: OpenTab[] = store.get<OpenTab[]>(TABS_KEY, []).filter((t) => t && typeof t.id === 'string');

  const navSeam = q(app, '.fs-resizer[data-edge="nav"]');
  const navFold = q(app, '.fs-nav-fold');
  const applyLayout = (save = true): void => {
    setStyleVar(app, '--fs-nav-w', `${layout.nav}px`);
    setStyleVar(app, '--fs-inspector-w', `${layout.insp}px`);
    setClass(app, 'is-nav-hidden', layout.navHidden);
    setClass(app, 'is-nav-mini', layout.mini && !layout.navHidden);
    setClass(app, 'is-inspector-hidden', layout.inspHidden);
    navSeam.setAttribute('aria-valuenow', String(layout.nav));
    setTitle(navFold, layout.navHidden ? 'Show the side panel' : 'Hide the side panel');
    navFold.setAttribute('aria-label', navFold.title);
    if (save) store.set(LAYOUT_KEY, layout);
  };
  applyLayout();

  const sections = new Map<string, View[]>();
  const index = new Map<View, number>();
  views.forEach((v, i) => {
    index.set(v, i);
    const sec = v.nav?.section ?? (v.id === 'settings' ? 'foot' : 'main');
    if (sec === 'none') return;
    const list = sections.get(sec) ?? [];
    list.push(v);
    sections.set(sec, list);
  });
  const orderOf = (v: View): number => v.id === 'home' ? -1e6 : v.nav?.order ?? index.get(v) ?? 0;
  const navItem = (v: View): HTMLElement => {
    const b = el<HTMLButtonElement>(`<button class="fs-nav-item" type="button" data-view="${v.id}">${icon(v.icon, 16)}<span class="fs-nav-label"></span><span class="fs-badge is-count fs-nav-count" hidden>0</span></button>`);
    setText(q(b, '.fs-nav-label'), v.title);
    b.title = v.title;
    return b;
  };
  for (const [sec, list] of sections) {
    if (sec === 'foot') continue;
    if (sec !== 'main') { const t = el('<p class="fs-nav-title"></p>'); setText(t, sec); navScroll.append(t); }
    const ul = el('<div class="fs-nav-list"></div>');
    for (const v of [...list].sort((a, b) => orderOf(a) - orderOf(b))) ul.append(navItem(v));
    navScroll.append(ul);
  }
  navFoot.append(el('<div class="fs-nav-sep"></div>'));
  for (const v of sections.get('foot') ?? []) navFoot.append(navItem(v));
  navFoot.append(
    el(`<button class="fs-nav-item" type="button" data-cmd="toggle-dock">${icon('agent', 16)}<span class="fs-nav-label">Agents</span></button>`),
    el(`<button class="fs-nav-item" type="button" data-cmd="preferences" data-prefs-open aria-haspopup="dialog" aria-expanded="false" title="Settings">${icon('settings', 16)}<span class="fs-nav-label">Settings</span></button>`),
  );
  const userRow = el(`<button class="fs-nav-user" type="button" aria-haspopup="menu" data-act="account"><span class="fs-row-avatar"></span><span class="fs-nav-user-text"><span class="fs-nav-user-name"></span><span class="fs-nav-user-role"></span></span>${icon('more', 14)}</button>`);
  setText(q(userRow, '.fs-row-avatar'), initials(user.name));
  setText(q(userRow, '.fs-nav-user-name'), user.name);
  setText(q(userRow, '.fs-nav-user-role'), user.role === 'owner' ? 'Owner' : 'Member');
  navFoot.append(userRow);

  for (const v of views) {
    const section = el(`<section class="fs-view" data-view="${v.id}" hidden></section>`);
    section.setAttribute('aria-label', v.title);
    stage.append(section);
    let insp: HTMLElement | null = null;
    if (v.inspector) { insp = el(`<div class="fs-insp" data-view="${v.id}" hidden></div>`); inspector.append(insp); }
    const item = app.querySelector<HTMLElement>(`.fs-nav-item[data-view="${v.id}"]`);
    slots.set(v.id, { view: v, section, insp, item, badge: item?.querySelector<HTMLElement>('.fs-nav-count') ?? null, mounted: false, inspMounted: false });
  }

  let busyOff: Disposer | null = null;
  let busyOwn: string | null = null;
  const jobs = new Map<string, { kind: string; progress: number }>();
  const paintBusy = (): void => {
    const text = busyOwn ?? (jobs.size === 1 ? (() => { const j = [...jobs.values()][0]; return j ? `Working: ${j.kind} ${Math.round(j.progress * 100)}%` : ''; })() : jobs.size > 1 ? `Working on ${jobs.size} jobs` : '');
    setText(busyText, text);
    if (text && !busyOff) busyOff = delayedIndicator(() => setClass(busy, 'is-shown', true), () => setClass(busy, 'is-shown', false));
    if (!text && busyOff) { busyOff(); busyOff = null; }
  };

  let prefs: Prefs | null = null;
  const pendingSections: Parameters<ViewContext['registerPrefsSection']>[0][] = [];
  const markGears = (open: boolean): void => {
    for (const b of Array.from(app.querySelectorAll<HTMLElement>('[data-prefs-open]'))) b.setAttribute('aria-expanded', String(open));
  };
  const openPrefs = (section?: string): void => {
    if (!prefs) {
      prefs = new Prefs({ confirm: confirmAction, toast: (t, k) => toast(t, k) });
      prefs.onClose = () => markGears(false);
      for (const s of pendingSections) prefs.add(s);
    }
    prefs.show(section);
    markGears(true);
  };

  const go = (id: string, rest = ''): void => {
    const hash = rest ? `#/${id}/${rest}` : `#/${id}`;
    if (location.hash === hash) route(); else location.hash = hash;
  };

  const ctx: ViewContext = {
    user,
    commands,
    toast: (text, kind, action) => toast(text, kind, action),
    confirm: (title, text, okLabel, danger) => confirmAction(title, text, okLabel, danger),
    prompt: (title, value, o) => promptText(title, value, o),
    openPrefs,
    setTitle: (text) => { setText(docTitle, text); document.title = text && text !== 'Home' ? `${text} · FormSocial` : 'FormSocial'; },
    setStatus: (text, warn = false) => { setText(hint, text); setClass(hint, 'is-warn', warn); },
    setBusy: (text) => { busyOwn = text; paintBusy(); },
    openTab: (t) => {
      const at = tabs.findIndex((x) => x.id === t.id);
      if (at >= 0) tabs[at] = { ...tabs[at], ...t }; else tabs.push(t);
      paintTabs();
    },
    closeTab: (id) => closeTab(id),
    registerPrefsSection: (s) => { if (prefs) prefs.add(s); else pendingSections.push(s); },
    go,
    on,
    refreshChrome: () => refreshChrome(),
    refreshNav: () => queueCounts(),
  };

  const strip = new TabStrip(q(app, '.fs-tabs'), {
    activate: (id) => { const t = tabs.find((x) => x.id === id); if (t) go(t.viewId, t.rest ?? ''); },
    close: (id) => closeTab(id),
  });
  const isActive = (t: OpenTab): boolean => !!current && t.viewId === current.view.id && (t.rest ?? '') === currentRest;
  function paintTabs(): void {
    strip.render(tabs.map((t) => ({ id: t.id, title: t.title, active: isActive(t), saving: !!t.saving })));
    setClass(app, 'has-tabs', tabs.length > 0);
    q(app, '.fs-tabs').toggleAttribute('inert', tabs.length === 0);
    store.set(TABS_KEY, tabs.map(({ id, title, viewId, rest }) => ({ id, title, viewId, rest: rest ?? '' })));
  }
  function closeTab(id: string): void {
    const at = tabs.findIndex((t) => t.id === id);
    const t = tabs[at];
    if (!t) return;
    const wasActive = isActive(t);
    tabs.splice(at, 1);
    paintTabs();
    if (wasActive) { const next = tabs[at] ?? tabs[at - 1]; if (next) go(next.viewId, next.rest ?? ''); else go(t.viewId); }
  }

  const actions: FrameActions = {
    views: () => views,
    current: () => current?.view.id ?? '',
    go,
    palette: () => palette.open(),
    shortcuts: () => (shortcuts ??= new ShortcutsDialog(commands)).show(),
    about: () => (aboutDlg ??= new AboutDialog()).show(),
    prefs: openPrefs,
    toggleNav: () => { layout.navHidden = !layout.navHidden; applyLayout(); refreshChrome(); },
    navShown: () => !layout.navHidden,
    toggleMini: () => { layout.mini = !layout.mini; applyLayout(); refreshChrome(); },
    navMini: () => layout.mini,
    toggleInspector: () => { layout.inspHidden = !layout.inspHidden; applyLayout(); refreshChrome(); },
    inspectorShown: () => !layout.inspHidden && !!current?.view.inspector,
    inspectorAvailable: () => !!current?.view.inspector,
    toggleDock: () => { document.dispatchEvent(new Event('formsocial:dock')); window.setTimeout(refreshChrome, 50); },
    dockOpen: () => document.documentElement.getAttribute('data-ft-dock') === 'open',
    signOut: () => {
      if (desktopShell()) { toast('The FormSocial app keeps you signed in on this Mac. Quit FormSocial to close it.', 'info'); return; }
      void api.post(ROUTES.auth + '/logout').catch(() => undefined).finally(() => { location.hash = ''; location.reload(); });
    },
    reload: () => { for (const s of slots.values()) if (s.mounted) s.view.reload?.(); queueCounts(); void loadCredits(); toast('Data reloaded from the server.'); },
    closeTab: () => { const t = tabs.find(isActive); if (t) closeTab(t.id); },
    closeOtherTabs: () => { const keep = tabs.find(isActive); tabs = keep ? [keep] : []; paintTabs(); },
    stepTab: (dir) => {
      if (!tabs.length) return;
      const at = tabs.findIndex(isActive);
      const next = tabs[(at + dir + tabs.length) % tabs.length] ?? tabs[0];
      if (next) go(next.viewId, next.rest ?? '');
    },
    tabCount: () => tabs.length,
    activeTab: () => tabs.some(isActive),
    toast: (t) => toast(t),
  };
  let shortcuts: ShortcutsDialog | null = null;
  let aboutDlg: AboutDialog | null = null;

  for (const v of views) {
    for (const c of v.commands ?? []) {
      if (commands.get(c.id)) continue;
      const own = c.enabled;
      const run = c.run;
      commands.add({
        ...c,
        enabled: () => (c.global || current?.view.id === v.id) && (own ? own() : true),
        run: (params) => { const s = slots.get(v.id); if (s) ensureMounted(s); return run(params); },
      });
    }
  }
  registerMissing(commands, frameCommands(actions));
  const palette = new Palette(commands);
  const menuBar = new MenuBar(q(app, '.fs-menubar'), commands, menuDefs(actions), { fallback: fallbackLabel });
  const publishMenu = new PopupMenu(commands, null, true, { fallback: fallbackLabel });
  publishMenu.setItems(PUBLISH_MORE);
  publishMenu.onClose = () => ctaMore.setAttribute('aria-expanded', 'false');
  const accountMenu = new PopupMenu(commands, null, true, { fallback: fallbackLabel });
  accountMenu.setItems(ACCOUNT_MENU);
  const toolsMore = q<HTMLButtonElement>(app, '.fs-tt-more');
  const moreMenu = new PopupMenu(commands, null, true, { fallback: fallbackLabel });
  moreMenu.onClose = () => toolsMore.setAttribute('aria-expanded', 'false');

  function refreshChrome(): void {
    for (const b of Array.from(app.querySelectorAll<HTMLElement>('[data-cmd]'))) {
      const id = b.dataset.cmd ?? '';
      const cmd = commands.get(id);
      const ok = !!cmd && commands.enabled(cmd);
      if (b instanceof HTMLButtonElement) setDisabled(b, !ok); else b.setAttribute('aria-disabled', String(!ok));
      if (cmd?.checked && !b.classList.contains('fs-nav-item')) setClass(b, 'is-on', cmd.checked());
      if (b.classList.contains('fs-tt-btn') || b.classList.contains('fs-icon-btn')) {
        const keys = cmd ? commands.keyLabel(cmd) : '';
        const label = cmd ? commands.label(cmd) : (fallbackLabel(id) ?? id);
        setTitle(b, keys ? `${label} (${keys})` : label);
      }
    }
    setClass(main, 'has-inspector', !!current?.view.inspector && !layout.inspHidden);
  }

  function ensureMounted(s: Slot): void {
    if (s.mounted) return;
    s.mounted = true;
    try { s.view.mount(s.section, ctx); } catch {
      s.section.append(el(`<div class="fs-empty"><span class="fs-empty-icon">${icon('warn', 20)}</span><span class="fs-empty-title">This screen could not start</span><span class="fs-empty-note">Reload the page. If it happens again, report it with what you did just before.</span></div>`));
    }
  }

  function route(): void {
    const parts = location.hash.replace(/^#\/?/, '').split('/');
    const id = decodeURIComponent(parts[0] ?? '');
    const rest = parts.slice(1).join('/');
    const next = slots.get(id) ?? slots.get('home');
    if (!next) return;
    if (current !== next) {
      if (current) {
        try { current.view.hide?.(); } catch { ctx.setStatus(''); }
        setHidden(current.section, true);
        if (current.insp) setHidden(current.insp, true);
        if (current.item) { current.item.removeAttribute('aria-current'); setClass(current.item, 'is-active', false); }
      }
      ensureMounted(next);
      setHidden(next.section, false);
      if (next.insp && next.view.inspector) {
        if (!next.inspMounted) { next.inspMounted = true; try { next.view.inspector(next.insp); } catch { next.insp.append(el('<p class="fs-note">The inspector could not start.</p>')); } }
        setHidden(next.insp, false);
      }
      if (next.item) { next.item.setAttribute('aria-current', 'page'); setClass(next.item, 'is-active', true); }
      current = next;
      ctx.setTitle(next.view.title);
      ctx.setStatus('');
    }
    currentRest = rest;
    try { next.view.show?.(rest); } catch { ctx.setStatus('This screen had a problem. Reload the page if it looks wrong.', true); }
    store.set(LAST_KEY, location.hash);
    paintTabs();
    refreshChrome();
  }

  app.addEventListener('click', (e) => {
    const t = e.target as HTMLElement;
    const navBtn = t.closest<HTMLElement>('.fs-nav-item[data-view]');
    if (navBtn?.dataset.view) { go(navBtn.dataset.view); return; }
    const cmdEl = t.closest<HTMLElement>('[data-cmd]');
    if (cmdEl?.dataset.cmd && !cmdEl.closest('.fs-menu')) { commands.run(cmdEl.dataset.cmd); refreshChrome(); return; }
    const act = t.closest<HTMLElement>('[data-act]');
    if (act?.dataset.act === 'bell') { go(slots.has('review') ? 'review' : 'home'); return; }
    if (act?.dataset.act === 'account') {
      if (accountMenu.isOpen) { accountMenu.close(); return; }
      accountMenu.openUnder(act, act === avatar, e.detail === 0);
    }
  });
  q(app, '.fs-brand').addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); commands.run('home'); } });
  ctaMore.addEventListener('click', (e) => {
    if (publishMenu.isOpen) { publishMenu.close(); return; }
    ctaMore.setAttribute('aria-expanded', 'true');
    publishMenu.openUnder(q(app, '.fs-cta'), true, e.detail === 0);
  });
  toolsMore.addEventListener('click', (e) => {
    if (moreMenu.isOpen) { moreMenu.close(); return; }
    const folded = (node: Element): boolean => getComputedStyle(node).display === 'none';
    const cmds = (ids: string[]): MenuItem[] => ids.filter((id) => folded(q(app, `.fs-title-tools > [data-cmd="${id}"]`)));
    const groups: MenuItem[][] = [
      cmds(['undo', 'redo']),
      cmds(['command-palette', 'agent-chat', 'toggle-dock', 'preferences']),
      [...cmds(['post-request-review']), ...(folded(ctaMore) ? [{ label: 'More Ways to Publish', items: PUBLISH_MORE }] : [])],
    ];
    moreMenu.setItems(groups.filter((g) => g.length).flatMap((g, i) => (i ? ['-', ...g] : g)));
    toolsMore.setAttribute('aria-expanded', 'true');
    moreMenu.openUnder(toolsMore, true, e.detail === 0);
  });

  document.addEventListener('keydown', (e) => {
    if (e.defaultPrevented || anyDialogOpen() || palette.isOpen || menuBar.isOpen) return;
    const combo = comboOf(e);
    if (NATIVE_COMBOS.has(combo)) return;
    if (scaleChord(e)) { e.preventDefault(); return; }
    const cmd = commands.forCombo(combo);
    if (!cmd) return;
    const t = e.target as HTMLElement | null;
    const typing = !!t && (t.isContentEditable || t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement || t instanceof HTMLSelectElement);
    if (typing && (!/(^|\+)(Mod|Alt)\+/.test(combo) || /^(Shift\+)?Mod\+[ZY]$/.test(combo))) return;
    if (!commands.enabled(cmd)) return;
    e.preventDefault();
    commands.run(cmd.id);
    refreshChrome();
  });
  commands.onChange = () => refreshChrome();
  syncNativeMenus(commands, () => menuDefs(actions), fallbackLabel);
  mountCaption(q(app, '.fs-titlebar'), (t) => t instanceof HTMLElement && (t.classList.contains('fs-titlebar') || t.classList.contains('fs-menubar') || t.classList.contains('fs-doc-title')));
  markForm();
  acceptIncoming((files) => { if (!commands.run('import', { files })) toast('FormSocial could not open those files here. Open Posts and try again.', 'error'); },
    (name) => toast(`FormSocial could not read ${name}.`, 'error'));
  document.addEventListener('nm:ui-settings-changed', () => refreshChrome());
  new MutationObserver(() => refreshChrome()).observe(document.documentElement, { attributes: true, attributeFilter: ['data-ft-dock'] });

  const resizer = (edge: 'nav' | 'inspector'): void => {
    const node = q(app, `.fs-resizer[data-edge="${edge}"]`);
    const limits = edge === 'nav' ? [NAV_MIN, NAV_MAX, NAV_DEFAULT] as const : [260, 520, 308] as const;
    const set = (w: number, save = true): void => { const v = Math.round(Math.max(limits[0], Math.min(limits[1], w))); if (edge === 'nav') layout.nav = v; else layout.insp = v; applyLayout(save); };
    node.addEventListener('pointerdown', (e) => {
      if (e.button !== 0 || (edge === 'nav' && layout.mini)) return;
      e.preventDefault();
      node.setPointerCapture(e.pointerId);
      setClass(node, 'is-dragging', true);
      const from = edge === 'nav' ? layout.nav : layout.insp, x0 = e.clientX;
      const move = (ev: PointerEvent): void => {
        const raw = from + (edge === 'nav' ? ev.clientX - x0 : x0 - ev.clientX);
        if (edge === 'nav' && raw < NAV_COLLAPSE) { set(from, false); up(); actions.toggleNav(); return; }
        set(raw, false);
      };
      const up = (): void => { applyLayout(); setClass(node, 'is-dragging', false); node.removeEventListener('pointermove', move); node.removeEventListener('pointerup', up); node.removeEventListener('pointercancel', up); };
      node.addEventListener('pointermove', move);
      node.addEventListener('pointerup', up);
      node.addEventListener('pointercancel', up);
    });
    node.addEventListener('dblclick', () => { if (edge !== 'nav' || !layout.mini) set(limits[2]); });
    node.addEventListener('keydown', (e) => {
      if (edge === 'nav' && layout.mini) return;
      const now = edge === 'nav' ? layout.nav : layout.insp;
      const step = (e.shiftKey ? 32 : 8) * (edge === 'nav' ? 1 : -1);
      const to = e.key === 'ArrowRight' ? now + step : e.key === 'ArrowLeft' ? now - step : e.key === 'Home' ? limits[0] : e.key === 'End' ? limits[1] : e.key === 'Enter' ? limits[2] : NaN;
      if (Number.isNaN(to)) return;
      e.preventDefault();
      set(to);
    });
  };
  resizer('nav');
  resizer('inspector');

  let countTimer = 0;
  function queueCounts(): void {
    window.clearTimeout(countTimer);
    countTimer = window.setTimeout(() => {
      for (const s of slots.values()) {
        const fn = s.view.nav?.count;
        if (!fn || !s.badge) continue;
        const badge = s.badge;
        Promise.resolve().then(fn).then((n) => {
          const v = Number.isFinite(n) ? Math.max(0, Math.round(n)) : 0;
          setText(badge, v > 999 ? '999+' : String(v));
          setHidden(badge, v === 0);
          setClass(s.item, 'has-count', v > 0);
        }).catch(() => { setHidden(badge, true); setClass(s.item, 'has-count', false); });
      }
      api.get<{ reviews: unknown[] }>(ROUTES.review + '/queue').then((r) => {
        const n = r.reviews.length;
        setClass(bell, 'has-dot', n > 0);
        setTitle(bell, n > 0 ? `${n} ${n === 1 ? 'review waits' : 'reviews wait'} for you` : 'No reviews waiting');
      }).catch(() => setClass(bell, 'has-dot', false));
    }, 300);
  }

  let creditTimer = 0;
  async function loadCredits(): Promise<void> {
    try {
      const s = await api.get<{ configured: boolean; subscription: { credits_left: number } | null }>(ROUTES.speech + '/status');
      const left = s.subscription?.credits_left;
      setText(credits, s.configured && typeof left === 'number' ? `ElevenLabs ${left.toLocaleString()} left` : s.configured ? 'ElevenLabs' : 'ElevenLabs not set up');
    } catch { setText(credits, ''); }
  }

  let down = false;
  const ping = (): void => {
    fetch('/healthz', { cache: 'no-store' }).then((r) => r.ok).catch(() => false).then((ok) => {
      if (ok === !down) return;
      down = !ok;
      setClass(q(conn, '.fs-st-dot'), 'is-ok', ok);
      setClass(q(conn, '.fs-st-dot'), 'is-error', !ok);
      setText(q(conn, '.fs-st-conn-text'), ok ? 'Connected' : 'Server stopped');
      if (ok) { queueCounts(); for (const s of slots.values()) if (s.mounted) s.view.reload?.(); }
    });
  };
  window.setInterval(ping, 30000);
  window.addEventListener('online', ping);
  window.addEventListener('offline', ping);

  on<{ id?: string; kind?: string; status?: string; progress?: number }>('job', (j) => {
    if (!j?.id) return;
    if (j.status === 'running' || j.status === 'queued') jobs.set(j.id, { kind: j.kind ?? 'job', progress: j.progress ?? 0 });
    else jobs.delete(j.id);
    paintBusy();
  });
  for (const topic of ['post', 'review', 'job', 'take'] as const) on(topic, () => queueCounts());
  on('take', () => { window.clearTimeout(creditTimer); creditTimer = window.setTimeout(() => void loadCredits(), 1000); });

  for (const v of views) { try { v.setup?.(ctx); } catch { ctx.setStatus(`${v.title} could not finish starting.`, true); } }

  let first = location.hash;
  if (!first || first === '#' || first === '#/') {
    let mode = 'home';
    try { mode = localStorage.getItem(OPEN_KEY) === 'last' ? 'last' : 'home'; } catch { mode = 'home'; }
    const last = store.get<string>(LAST_KEY, '');
    first = mode === 'last' && last ? last : '#/home';
    history.replaceState(null, '', first);
  }
  window.addEventListener('hashchange', route);
  route();
  queueCounts();
  void loadCredits();

  if (opts.mountDock) {
    try { opts.mountDock(q(app, '#dock-slot'), user); } catch { ctx.setStatus('The terminal and agents panel could not start.', true); }
  }
}
