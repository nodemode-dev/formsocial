import { onAndroid, openAuth } from '../../android';
import type { Account, PlatformSpec } from '../../api/types';
import { desktopShell, el, patchList, q, setHidden, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { PLATFORM_ICON, ago, sentence } from '../posts/shared';
import { ACCOUNT_LABEL, BRAND, NAMES, ORDER, act, modeText, type Connector } from './data';
import { accountDialog, credentialDialog } from './dialogs';
import type { Store } from './state';

export class AccountsSection {
  readonly root: HTMLElement;
  private readonly grid: HTMLElement;
  private readonly err: HTMLElement;
  private specs = new Map<string, PlatformSpec>();
  private msgs = new Map<string, { text: string; error: boolean }>();
  private busy = new Set<string>();
  private waitingFocus = '';

  constructor(private readonly s: Store) {
    this.root = el(`<section class="fs-section fs-pub-accounts" aria-label="Accounts and connectors">
  <div class="fs-section-head"><h2 class="fs-section-title">Accounts</h2><span class="fs-note" data-k="sub"></span>
    <div class="fs-section-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="check-all">${icon('refresh', 14)}Check all</button></div></div>
  <p class="fs-note is-error" role="alert" data-k="err" hidden></p>
  <div class="fs-pub-plats"></div>
</section>`);
    this.grid = q(this.root, '.fs-pub-plats');
    this.err = q(this.root, '[data-k="err"]');
    setHidden(q(this.root, '[data-act="check-all"]'), !s.owner);
    this.root.addEventListener('click', (e) => this.click(e));
    this.root.addEventListener('click', (e) => this.fold(e));
    s.on('accounts', () => this.paint());
    this.paint();
    const back = (): void => {
      const id = this.waitingFocus;
      if (!id || document.visibilityState === 'hidden') return;
      this.waitingFocus = '';
      void this.finish(id);
    };
    window.addEventListener('focus', back);
    document.addEventListener('visibilitychange', back);
  }

  private async finish(id: string): Promise<void> {
    try {
      const out = await act.oauthFinish(id);
      if (out.finished && !out.ok) { this.say(id, out.message || 'The sign-in did not finish. Press Connect again.', true); return; }
    } catch (e) {
      this.say(id, `The sign-in did not finish. ${sentence(e)}`, true);
      return;
    }
    await this.check(id, 'Checking the sign-in you just made...');
  }

  setSpecs(list: PlatformSpec[]): void { this.specs = new Map(list.map((p) => [p.id, p])); this.paint(); }

  async checkAll(): Promise<void> {
    if (!this.s.owner) { this.s.ctx.toast('Only the owner can check accounts.', 'error'); return; }
    if (!this.s.accounts.length) { this.s.ctx.toast('There are no accounts to check yet. Add one first.'); return; }
    await Promise.all(this.s.accounts.map((a) => this.check(a.id)));
    const bad = this.s.accounts.filter((a) => a.state !== 'ok').length;
    this.s.ctx.toast(bad ? `${bad} ${bad === 1 ? 'account needs' : 'accounts need'} attention. Read the note under each one.` : 'Every account works.', bad ? 'error' : 'info');
  }

  focusPlatform(p: string): void { this.grid.querySelector<HTMLElement>(`[data-key="${CSS.escape(p)}"] [data-act="add"]`)?.focus(); }

  paint(): void {
    setText(this.err, [this.s.connectorsError, this.s.accountsError].filter(Boolean).join(' '));
    setHidden(this.err, !this.s.connectorsError && !this.s.accountsError);
    const n = this.s.accounts.length;
    setText(q(this.root, '[data-k="sub"]'), n ? `${n} ${n === 1 ? 'account' : 'accounts'}` : 'No accounts yet');
    const known = [...ORDER, ...[...this.s.connectors.keys()].filter((p) => !ORDER.includes(p))];
    patchList(this.grid, known, {
      key: (p) => p,
      create: (p) => { const n2 = this.card(); this.paintCard(n2, p); return n2; },
      update: (n2, p) => this.paintCard(n2, p),
    });
  }

  private card(): HTMLElement {
    return el(`<section class="fs-panel fs-pub-plat">
  <div class="fs-panel-head"><span class="fs-panel-title"><span class="fs-format" data-k="tag"></span><span data-k="name"></span></span><a class="fs-link fs-pub-brand" data-k="brand" target="_blank" rel="noopener noreferrer"></a>
    <div class="fs-panel-tools"><button class="fs-btn fs-btn-sm" type="button" data-act="add">${icon('plus', 14)}Add account</button></div></div>
  <div class="fs-group-body">
    <p class="fs-note fs-pub-mode" data-k="mode"></p>
    <p class="fs-note fs-pub-public" data-k="public"><span class="fs-badge" data-k="pub-badge"></span><span data-k="pub-text"></span></p>
    <div class="fs-list fs-pub-accts" data-k="accts"></div>
    <p class="fs-note" data-k="none">No account yet.</p>
    <button class="fs-prop-section" type="button" aria-expanded="false" data-fold="setup">${icon('chevronDown', 14)}How to set this up</button>
    <div class="fs-pub-fold" data-body="setup" hidden><p class="fs-pub-pre" data-k="setup"></p></div>
    <button class="fs-prop-section" type="button" aria-expanded="false" data-fold="unv">${icon('chevronDown', 14)}Not yet confirmed <span class="fs-badge is-count" data-k="unv-n">0</span></button>
    <div class="fs-pub-fold" data-body="unv" hidden><ul class="fs-pub-ul" data-k="unv"></ul></div>
  </div>
</section>`);
  }

  private paintCard(n: HTMLElement, p: string): void {
    const c = this.s.connectors.get(p);
    const spec = this.specs.get(p);
    const name = c?.name ?? spec?.name ?? NAMES[p] ?? p;
    setText(q(n, '[data-k="tag"]'), PLATFORM_ICON[p] ?? p.slice(0, 2).toUpperCase());
    setText(q(n, '[data-k="name"]'), name);
    const brand = q<HTMLAnchorElement>(n, '[data-k="brand"]');
    const handle = spec?.handle || BRAND[p]?.handle || '';
    const url = spec?.url || BRAND[p]?.url || '';
    setText(brand, handle);
    if (url) brand.href = url; else brand.removeAttribute('href');
    setTitle(brand, url ? `Open ${handle} on ${name}` : '');
    setHidden(brand, !handle);
    const add = q<HTMLButtonElement>(n, '[data-act="add"]');
    add.dataset.platform = p;
    add.setAttribute('aria-label', `Add a ${name} account`);
    setHidden(add, !this.s.owner || !c);
    const waiting = !this.s.connectors.size && !this.s.connectorsError;
    setText(q(n, '[data-k="mode"]'), c ? modeText(c) : waiting ? ' ' : `FormSocial has no connector for ${name} in this version.`);
    setHidden(q(n, '[data-fold="setup"]'), !c);
    const pub = q(n, '[data-k="public"]');
    const needs = !!c?.needs_public_url;
    setHidden(pub, !needs);
    if (needs) {
      const ok = !!this.s.links?.available;
      const b = q(pub, '[data-k="pub-badge"]');
      if (b.dataset.st !== (ok ? 'ok' : 'expired')) b.dataset.st = ok ? 'ok' : 'expired';
      setText(b, ok ? 'Public address set' : 'Needs a public address');
      setText(q(pub, '[data-k="pub-text"]'), ok ? ` ${name} fetches files from ${this.s.links?.public_url ?? ''}.` : ` ${this.s.links?.message ?? `${name} fetches files from a public https address, and none could be read.`}`);
    }
    setText(q(n, '[data-k="setup"]'), c?.setup || 'No setup steps were given.');
    const unv = c?.unverified ?? [];
    setText(q(n, '[data-k="unv-n"]'), String(unv.length));
    patchList(q(n, '[data-k="unv"]'), unv.map((t, i) => ({ t, k: String(i) })), {
      key: (x) => x.k,
      create: (x) => { const li = el('<li></li>'); setText(li, x.t); return li; },
      update: (li, x) => setText(li, x.t),
    });
    setHidden(q(n, '[data-fold="unv"]'), !unv.length);
    const mine = this.s.accounts.filter((a) => a.platform === p);
    patchList(q(n, '[data-k="accts"]'), mine, {
      key: (a) => a.id,
      create: (a) => { const r = this.row(); this.paintRow(r, a, c); return r; },
      update: (r, a) => this.paintRow(r, a, c),
    });
    setHidden(q(n, '[data-k="none"]'), mine.length > 0);
  }

  private row(): HTMLElement {
    return el(`<div class="fs-pub-acct">
  <div class="fs-row"><span class="fs-row-icon">${icon('user', 14)}</span><span class="fs-row-main"><span class="fs-row-title" data-k="handle"></span><span class="fs-row-sub" data-k="sub"></span></span><span class="fs-row-meta"><span class="fs-badge" data-k="state"></span></span></div>
  <div class="fs-pub-acct-tools">
    <button class="fs-btn fs-btn-sm" type="button" data-act="check">${icon('check', 14)}Check</button>
    <button class="fs-btn fs-btn-sm" type="button" data-act="connect">${icon('external', 14)}Connect</button>
    <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="cred">${icon('key', 14)}Sign-in details</button>
    <button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="edit">${icon('edit', 14)}Edit</button>
    <button class="fs-icon-btn is-sm" type="button" data-act="delete">${icon('trash', 14)}</button>
  </div>
  <p class="fs-note fs-pub-acct-msg" role="status" aria-live="polite" hidden></p>
</div>`);
  }

  private paintRow(r: HTMLElement, a: Account, c: Connector | undefined): void {
    r.dataset.account = a.id;
    setText(q(r, '[data-k="handle"]'), a.handle || 'No handle');
    const set = !!this.s.credSet[a.id];
    const needsCred = !!c && c.fields.some((f) => f.filled_by === '' || f.filled_by === 'owner');
    const reported = this.s.reported.get(a.id) || a.meta?.reported_handle || '';
    const meta = Object.entries(a.meta ?? {}).filter(([k, v]) => v && k !== 'reported_handle' && k !== 'resume_container').map(([k, v]) => `${k} ${v}`);
    const parts = [a.label, needsCred ? (set ? 'Sign-in details set' : 'Sign-in details not set') : 'Needs no sign-in', ...meta, reported ? `${c?.name ?? a.platform} says ${reported}` : '', a.checked_at ? `checked ${ago(a.checked_at)}` : ''];
    setText(q(r, '[data-k="sub"]'), parts.filter(Boolean).join(' · '));
    const st = q(r, '[data-k="state"]');
    if (st.dataset.st !== a.state) st.dataset.st = a.state;
    setText(st, ACCOUNT_LABEL[a.state] ?? a.state);
    const owner = this.s.owner;
    const busy = this.busy.has(a.id);
    for (const [k, show] of [['check', owner && !!c], ['connect', owner && !!c?.oauth && !(a.platform === 'x' && a.meta?.mode !== 'api')], ['cred', owner && needsCred], ['edit', owner], ['delete', owner]] as const) {
      const b = q<HTMLButtonElement>(r, `[data-act="${k}"]`);
      setHidden(b, !show);
      if (b.disabled !== busy) b.disabled = busy;
    }
    const del = q(r, '[data-act="delete"]');
    del.setAttribute('aria-label', `Delete the account ${a.handle}`);
    setTitle(del, 'Delete account');
    const m = this.msgs.get(a.id);
    const msg = q(r, '.fs-pub-acct-msg');
    setText(msg, m?.text ?? '');
    msg.classList.toggle('is-error', !!m?.error);
    setHidden(msg, !m?.text);
  }

  private say(id: string, text: string, error = false): void {
    if (text) this.msgs.set(id, { text, error }); else this.msgs.delete(id);
    this.paint();
  }

  private click(e: MouseEvent): void {
    const b = (e.target as HTMLElement).closest<HTMLElement>('[data-act]');
    if (!b) return;
    const actName = b.dataset.act;
    if (actName === 'check-all') { void this.checkAll(); return; }
    if (actName === 'add') { void this.add(b.dataset.platform ?? ''); return; }
    const id = b.closest<HTMLElement>('[data-account]')?.dataset.account ?? '';
    const a = this.s.account(id);
    if (!a) return;
    if (actName === 'check') void this.check(id);
    else if (actName === 'connect') void this.connect(a);
    else if (actName === 'cred') void this.cred(a);
    else if (actName === 'edit') void this.edit(a);
    else if (actName === 'delete') void this.remove(a);
  }

  private fold(e: MouseEvent): void {
    const f = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-fold]');
    if (!f) return;
    const open = f.getAttribute('aria-expanded') !== 'true';
    f.setAttribute('aria-expanded', String(open));
    const body = f.parentElement?.querySelector<HTMLElement>(`[data-body="${f.dataset.fold}"]`);
    if (body) setHidden(body, !open);
  }

  private async add(p: string): Promise<void> {
    const spec = this.specs.get(p);
    const a = await accountDialog().ask(p, null, spec?.handle || BRAND[p]?.handle || '');
    if (!a) return;
    this.s.putAccount(a, false);
    const c = this.s.connectors.get(p);
    const needsCred = !!c && c.fields.some((f) => f.filled_by === '' || f.filled_by === 'owner');
    this.say(a.id, needsCred ? 'Added. Now press Sign-in details and paste what the setup steps name, then Check.' : 'Added. Press Check to make sure it works.');
  }

  private async edit(a: Account): Promise<void> {
    const out = await accountDialog().ask(a.platform, a, '');
    if (out) { this.s.putAccount(out); this.say(out.id, 'Saved.'); }
  }

  private async cred(a: Account): Promise<void> {
    const c = this.s.connectors.get(a.platform);
    if (!c) return;
    const out = await credentialDialog().ask(a, c, !!this.s.credSet[a.id]);
    if (out) { this.s.putAccount(out, true); this.say(out.id, c.oauth ? 'Saved. Press Connect to finish signing in, then Check.' : 'Saved. Press Check to make sure it works.'); }
  }

  private async remove(a: Account): Promise<void> {
    const name = this.s.connectors.get(a.platform)?.name ?? a.platform;
    if (!(await this.s.ctx.confirm('Delete this account?', `The ${name} account ${a.handle} and its saved sign-in details go away. Posts are not touched.`, 'Delete account', true))) return;
    try {
      await act.removeAccount(a.id);
      this.msgs.delete(a.id);
      this.s.dropAccount(a.id);
      this.s.ctx.toast(`The ${name} account is deleted.`);
    } catch (e) { this.say(a.id, `The account is still there. ${sentence(e)}`, true); }
  }

  async check(id: string, note = 'Checking...'): Promise<void> {
    const a = this.s.account(id);
    if (!a) return;
    this.busy.add(id);
    this.say(id, note);
    try {
      const out = await act.check(id);
      if (out.handle) this.s.reported.set(id, out.handle);
      this.busy.delete(id);
      this.msgs.set(id, { text: out.message || (out.ok ? 'It works.' : 'The check did not pass.'), error: !out.ok });
      this.s.putAccount(out.account);
    } catch (e) {
      this.busy.delete(id);
      this.say(id, `The check did not run. ${sentence(e)}`, true);
    }
  }

  private async connect(a: Account): Promise<void> {
    const name = this.s.connectors.get(a.platform)?.name ?? a.platform;
    if (onAndroid() || desktopShell()) {
      try {
        const out = await act.oauth(a.id);
        const opened = onAndroid() ? await openAuth(out.url) : !!window.open(out.url, '_blank');
        if (!opened && onAndroid()) { this.say(a.id, `FormSocial could not open the ${name} sign-in page. Install or update a web browser, then press Connect again.`, true); return; }
        this.waitingFocus = a.id;
        this.say(a.id, `Finish signing in to ${name} in the browser, then come back here. FormSocial completes the sign-in when you return. The platform must allow the address ${out.redirect_uri}.`);
      } catch (e) {
        this.say(a.id, `Connect did not start. ${sentence(e)}`, true);
      }
      return;
    }
    const win = window.open('about:blank', '_blank');
    if (win) win.opener = null;
    try {
      const out = await act.oauth(a.id);
      if (!win) { this.say(a.id, `The browser blocked the new tab. Allow pop-ups for FormSocial and press Connect again.`, true); return; }
      win.location.href = out.url;
      this.waitingFocus = a.id;
      this.say(a.id, `Finish signing in to ${name} in the new tab. FormSocial checks the account when you come back. The platform must allow the address ${out.redirect_uri}.`);
    } catch (e) {
      win?.close();
      this.say(a.id, `Connect did not start. ${sentence(e)}`, true);
    }
  }
}
