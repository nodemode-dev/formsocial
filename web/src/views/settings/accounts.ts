import { api } from '../../api/client';
import { ROUTES, type Account, type PlatformSpec } from '../../api/types';
import type { PrefsSection, ViewContext } from '../../ui/frame/api';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { errText, grp, note, ownerOnly, say } from './rows';

interface Field { name: string; label: string; help: string }
interface Platform extends PlatformSpec { fields: Field[]; researched: boolean; note: string }

const STATE: Record<Account['state'], string> = { unchecked: 'Not checked', ok: 'Working', expired: 'Expired', failed: 'Failed' };

class AccountDialog extends Dialog {
  private readonly platformSel = el<HTMLSelectElement>('<select aria-label="Platform"></select>');
  private readonly handle = el<HTMLInputElement>('<input class="fs-input" type="text" spellcheck="false" placeholder="@yourname">');
  private readonly label = el<HTMLInputElement>('<input class="fs-input" type="text" placeholder="Main brand account">');
  private readonly fields = el('<div class="fs-set-fields"></div>');
  private readonly msg = el('<p class="fs-note"></p>');
  private readonly ok: HTMLButtonElement;
  private platformRow: HTMLElement;
  private editing: Account | null = null;
  private platforms: Platform[] = [];
  private done: (() => void) | null = null;

  constructor() {
    super('Add an account', 520);
    this.platformRow = this.field('Platform', this.platformSel);
    enhanceSelect(this.platformSel);
    this.field('Handle', this.handle);
    this.field('Name in FormSocial', this.label);
    this.body.append(this.fields, this.msg);
    this.button('Cancel', 'ghost', () => this.close());
    this.ok = this.button('Save', 'primary', () => void this.save());
    this.platformSel.addEventListener('change', () => this.paintFields());
  }

  show(platforms: Platform[], acct: Account | null, credSet: boolean, done: () => void, platformId = ''): void {
    this.platforms = platforms;
    this.editing = acct;
    this.done = done;
    this.setTitle(acct ? 'Edit the account' : 'Add an account');
    this.platformSel.replaceChildren(...platforms.map((p) => { const o = document.createElement('option'); o.value = p.id; o.textContent = p.name; return o; }));
    this.platformSel.value = acct?.platform ?? (platformId || platforms[0]?.id || '');
    setHidden(this.platformRow, !!acct);
    this.handle.value = acct?.handle ?? '';
    this.label.value = acct?.label ?? '';
    this.fields.dataset.cred = credSet ? 'set' : 'unset';
    this.paintFields();
    say(this.msg, '');
    this.open(acct || platformId ? this.handle : (this.platformSel.nextElementSibling as HTMLElement | null));
  }

  private platform(): Platform | undefined { return this.platforms.find((p) => p.id === this.platformSel.value); }

  private paintFields(): void {
    const p = this.platform();
    const set = this.fields.dataset.cred === 'set';
    type Item = { key: string; f: Field | null; text: string };
    const items: Item[] = [];
    if (p?.fields.length) {
      items.push({ key: `${p.id}:head`, f: null, text: `Sign-in details for ${p.name}: ${this.editing && set ? 'set. Fill a field only to replace it.' : 'not set.'} They are kept sealed and never shown again.` });
      for (const f of p.fields) items.push({ key: `${p.id}:${f.name}`, f, text: '' });
    } else if (p) items.push({ key: `${p.id}:none`, f: null, text: p.note || `FormSocial does not know yet which sign-in details ${p.name} needs.` });
    patchList(this.fields, items, {
      key: (x) => x.key,
      create: (x) => {
        if (!x.f) { const n = el('<p class="fs-note"></p>'); setText(n, x.text); return n; }
        const r = el('<label class="fs-field is-stack"><span></span><input class="fs-input is-mono" type="password" autocomplete="off" spellcheck="false"><span class="fs-note"></span></label>');
        setText(q(r, 'span'), x.f.label);
        setText(q(r, '.fs-note'), x.f.help);
        q<HTMLInputElement>(r, 'input').dataset.name = x.f.name;
        return r;
      },
      update: (n, x) => { if (!x.f) setText(n, x.text); else q<HTMLInputElement>(n, 'input').value = ''; },
    });
  }

  private async save(): Promise<void> {
    const p = this.platform();
    const handle = this.handle.value.trim();
    if (!handle) { say(this.msg, 'Give the account handle.', true); this.handle.focus(); return; }
    const cred: Record<string, string> = {};
    for (const i of Array.from(this.fields.querySelectorAll<HTMLInputElement>('input[data-name]'))) if (i.value.trim()) cred[i.dataset.name ?? ''] = i.value.trim();
    setDisabled(this.ok, true);
    try {
      let id = this.editing?.id ?? '';
      if (this.editing) await api.patch(`${ROUTES.accounts}/${encodeURIComponent(id)}`, { handle, label: this.label.value.trim() });
      else {
        const out = await api.post<{ account: Account }>(ROUTES.accounts, { platform: p?.id ?? '', handle, label: this.label.value.trim(), meta: {} });
        id = out.account.id;
      }
      if (Object.keys(cred).length) await api.put(`${ROUTES.accounts}/${encodeURIComponent(id)}/credential`, cred);
      this.close();
      this.done?.();
    } catch (e) { say(this.msg, errText(e), true); } finally { setDisabled(this.ok, false); }
  }
}

export function accountsSection(ctx: ViewContext): PrefsSection {
  const owner = ctx.user.role === 'owner';
  let reload: () => void = () => undefined;
  let dlg: AccountDialog | null = null;

  const mount = (root: HTMLElement): void => {
    const moved = el(`<div class="fs-field fs-prefs-run"><span>Accounts are now managed on the Publish screen, where you can also check them and connect them.</span><button class="fs-btn fs-btn-sm" type="button">${icon('publish', 14)}Open Publish</button></div>`);
    q(moved, 'button').addEventListener('click', (e) => {
      (e.currentTarget as HTMLElement).closest('.fs-scrim')?.querySelector<HTMLElement>('[data-close]')?.click();
      ctx.go('publish');
    });
    root.append(moved);
    const g1 = grp('Platforms');
    const plist = el('<div class="fs-list fs-set-platforms"></div>');
    g1.append(note('How each platform is posted to. Checking an account, connecting by sign-in and each platform\'s setup steps are on the Publish screen.'), plist);
    const g2 = grp('Your accounts');
    const alist = el('<div class="fs-list"></div>');
    const empty = note('No accounts yet.');
    const msg = note('');
    const add = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button">${icon('plus', 14)}Add an account</button>`);
    g2.append(alist, empty, msg, add);
    if (!owner) { setDisabled(add, true); g2.append(note(ownerOnly)); }
    root.append(g1, g2);

    let platforms: Platform[] = [];
    let accounts: Account[] = [];
    let credSet: Record<string, boolean> = {};
    const name = (id: string): string => platforms.find((p) => p.id === id)?.name ?? id;

    const paint = (): void => {
      patchList(plist, platforms, {
        key: (p) => p.id,
        create: () => el(`<div class="fs-row"><span class="fs-row-icon">${icon('link', 16)}</span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><button class="fs-btn fs-btn-sm fs-btn-ghost" type="button" data-act="add">Add</button></span></div>`),
        update: () => undefined,
      });
      for (const n of Array.from(plist.children) as HTMLElement[]) {
        const p = platforms.find((x) => x.id === n.dataset.key);
        if (!p) continue;
        setText(q(n, '.fs-row-title'), `${p.name}${p.handle ? ` · ${p.handle}` : ''}`);
        setText(q(n, '.fs-row-sub'), `Posting: ${p.posting || 'not known yet'}${p.researched ? '' : ' · cannot be posted to in this build'}`);
        setDisabled(q<HTMLButtonElement>(n, '[data-act="add"]'), !owner);
      }
      patchList(alist, accounts, {
        key: (a) => a.id,
        create: () => el(`<div class="fs-row"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-badge"></span><button class="fs-icon-btn is-sm" type="button" data-act="edit" aria-label="Edit">${icon('edit', 14)}</button><button class="fs-icon-btn is-sm" type="button" data-act="del" aria-label="Delete">${icon('trash', 14)}</button></span></div>`),
        update: () => undefined,
      });
      for (const n of Array.from(alist.children) as HTMLElement[]) {
        const a = accounts.find((x) => x.id === n.dataset.key);
        if (!a) continue;
        setText(q(n, '.fs-row-avatar'), name(a.platform).slice(0, 2));
        setText(q(n, '.fs-row-title'), a.label || a.handle);
        setText(q(n, '.fs-row-sub'), `${name(a.platform)} · ${a.handle} · sign-in details ${credSet[a.id] ? 'set' : 'not set'}`);
        const b = q(n, '.fs-badge');
        b.dataset.st = a.state;
        setText(b, STATE[a.state]);
        for (const x of Array.from(n.querySelectorAll<HTMLButtonElement>('[data-act]'))) setDisabled(x, !owner);
      }
      setHidden(empty, accounts.length > 0);
    };

    const loadAll = async (): Promise<void> => {
      try {
        const [p, a] = await Promise.all([api.get<{ platforms: Platform[] }>(`${ROUTES.accounts}/platforms`), api.get<{ accounts: Account[]; credential_set: Record<string, boolean> }>(ROUTES.accounts)]);
        platforms = p.platforms;
        accounts = a.accounts;
        credSet = a.credential_set ?? {};
        say(msg, '');
        paint();
      } catch (e) { say(msg, errText(e), true); }
    };
    reload = () => void loadAll();
    const openDlg = (acct: Account | null, platformId = ''): void => {
      dlg ??= new AccountDialog();
      dlg.show(platforms, acct, acct ? !!credSet[acct.id] : false, () => { ctx.toast(acct ? 'Account saved.' : 'Account added.'); void loadAll(); }, platformId);
    };
    add.addEventListener('click', () => openDlg(null));
    plist.addEventListener('click', (e) => {
      const id = (e.target as HTMLElement).closest<HTMLElement>('[data-act="add"]')?.closest<HTMLElement>('.fs-row')?.dataset.key;
      if (id) openDlg(null, id);
    });
    alist.addEventListener('click', (e) => {
      const t = e.target as HTMLElement;
      const act = t.closest<HTMLElement>('[data-act]')?.dataset.act;
      const a = accounts.find((x) => x.id === t.closest<HTMLElement>('.fs-row')?.dataset.key);
      if (!a || !act) return;
      if (act === 'edit') openDlg(a);
      if (act === 'del') {
        void ctx.confirm('Delete this account?', `${a.label || a.handle} and its sign-in details are removed from FormSocial. Nothing changes on ${name(a.platform)} itself.`, 'Delete', true).then(async (ok) => {
          if (!ok) return;
          try { await api.del(`${ROUTES.accounts}/${encodeURIComponent(a.id)}`); ctx.toast('Account deleted.'); void loadAll(); } catch (e) { say(msg, errText(e), true); }
        });
      }
    });
    void loadAll();
  };

  return { id: 'accounts', title: 'Accounts', icon: 'users', order: 40, mount, show: () => reload() };
}
