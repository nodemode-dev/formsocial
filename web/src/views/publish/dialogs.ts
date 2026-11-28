import type { Account } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { sentence } from '../posts/shared';
import { META, act, nameOfPlatform, short, type Connector, type Field } from './data';

export class AccountDialog extends Dialog {
  private readonly handle = el<HTMLInputElement>('<input class="fs-input" type="text" spellcheck="false" autocomplete="off">');
  private readonly label = el<HTMLInputElement>('<input class="fs-input" type="text" spellcheck="false" autocomplete="off" placeholder="For example brand">');
  private readonly metaBox = el('<div class="fs-pub-meta"></div>');
  private readonly msg = el('<p class="fs-note is-error" role="alert" hidden></p>');
  private readonly save: HTMLButtonElement;
  private platform = '';
  private editing: Account | null = null;
  private done: ((a: Account | null) => void) | null = null;

  constructor() {
    super('Add an account', 460);
    this.field('Handle', this.handle);
    this.field('Label', this.label);
    this.body.append(this.metaBox, this.msg);
    this.button('Cancel', 'ghost', () => this.close());
    this.save = this.button('Save', 'primary', () => void this.submit());
    this.body.addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT') { e.preventDefault(); void this.submit(); } });
    this.onClose = () => { const d = this.done; this.done = null; d?.(null); };
  }

  ask(platform: string, account: Account | null, handleHint: string): Promise<Account | null> {
    this.platform = platform;
    this.editing = account;
    const name = nameOfPlatform(platform);
    this.setTitle(account ? `Edit the ${name} account` : `Add a ${name} account`);
    this.handle.value = account?.handle ?? '';
    this.handle.placeholder = handleHint || 'The name on the platform';
    this.label.value = account?.label ?? '';
    const fields = META[platform] ?? [];
    this.metaBox.replaceChildren();
    for (const f of fields) {
      const now = account?.meta?.[f.key] ?? '';
      let control: HTMLInputElement | HTMLSelectElement;
      if (f.options) {
        const s = document.createElement('select');
        s.append(...[{ v: '', t: 'Not set' }, ...f.options].map((o) => { const x = document.createElement('option'); x.value = o.v; x.textContent = o.t; return x; }));
        s.value = f.options.some((o) => o.v === now) ? now : '';
        control = s;
      } else {
        control = el<HTMLInputElement>('<input class="fs-input" type="text" spellcheck="false" autocomplete="off">');
        control.value = now;
      }
      control.dataset.meta = f.key;
      const row = el('<label class="fs-field is-stack"><span></span></label>');
      setText(q(row, 'span'), f.label);
      row.append(control, el(`<span class="fs-note"></span>`));
      setText(row.lastElementChild, f.help);
      this.metaBox.append(row);
      if (control instanceof HTMLSelectElement) enhanceSelect(control);
    }
    setHidden(this.msg, true);
    this.save.disabled = false;
    this.open(this.handle);
    return new Promise((r) => { this.done = r; });
  }

  private async submit(): Promise<void> {
    const handle = this.handle.value.trim();
    if (!handle) { setText(this.msg, 'Type the handle the account has on the platform.'); setHidden(this.msg, false); this.handle.focus(); return; }
    const meta: Record<string, string> = { ...(this.editing?.meta ?? {}) };
    delete meta.reported_handle;
    for (const c of Array.from(this.metaBox.querySelectorAll<HTMLInputElement | HTMLSelectElement>('[data-meta]'))) {
      const v = c.value.trim();
      const k = c.dataset.meta as string;
      if (v) meta[k] = v; else delete meta[k];
    }
    this.save.disabled = true;
    try {
      const body = { handle, label: this.label.value.trim(), meta };
      const out = this.editing ? await act.editAccount(this.editing.id, body) : await act.addAccount({ platform: this.platform, ...body });
      const d = this.done;
      this.done = null;
      this.close();
      d?.(out.account);
    } catch (e) {
      setText(this.msg, `The account was not saved. ${sentence(e)}`);
      setHidden(this.msg, false);
      this.save.disabled = false;
    }
  }
}

export class CredentialDialog extends Dialog {
  private readonly intro = el('<p class="fs-note"></p>');
  private readonly list = el('<div class="fs-pub-cred"></div>');
  private readonly filled = el('<p class="fs-note"></p>');
  private readonly msg = el('<p class="fs-note is-error" role="alert" hidden></p>');
  private readonly save: HTMLButtonElement;
  private account: Account | null = null;
  private done: ((a: Account | null) => void) | null = null;

  constructor() {
    super('Sign-in details', 500);
    this.body.append(this.intro, this.list, this.filled, this.msg);
    this.button('Cancel', 'ghost', () => this.close());
    this.save = this.button('Save', 'primary', () => void this.submit());
    this.onClose = () => { const d = this.done; this.done = null; d?.(null); };
  }

  ask(account: Account, c: Connector, isSet: boolean): Promise<Account | null> {
    this.account = account;
    this.setTitle(`Sign-in details for ${c.name} ${short(account.handle, 30)}`);
    const own = c.fields.filter((f) => f.filled_by === '' || f.filled_by === 'owner');
    const auto = c.fields.filter((f) => f.filled_by !== '' && f.filled_by !== 'owner');
    setText(this.intro, `${isSet ? 'Details are saved for this account.' : 'No details are saved for this account yet.'} FormSocial never shows saved values. Saving replaces everything kept for this account${c.oauth ? ', including a sign-in made with Connect, so press Connect again afterwards' : ''}.`);
    patchList<Field>(this.list, own, {
      key: (f) => f.name,
      create: (f) => {
        const row = el(`<label class="fs-field is-stack"><span></span><input class="fs-input" spellcheck="false" autocomplete="off"><span class="fs-note"></span></label>`);
        setText(q(row, 'span'), f.label);
        const input = q<HTMLInputElement>(row, 'input');
        input.type = f.secret ? 'password' : 'text';
        input.dataset.name = f.name;
        setText(q(row, '.fs-note'), f.help);
        return row;
      },
      update: () => undefined,
    });
    for (const i of Array.from(this.list.querySelectorAll<HTMLInputElement>('input'))) i.value = '';
    setText(this.filled, auto.length ? `Filled in by FormSocial: ${auto.map((f) => f.label).join(', ')}.` : '');
    setHidden(this.filled, !auto.length);
    setHidden(this.msg, true);
    this.save.disabled = !own.length;
    if (!own.length) setText(this.intro, `${c.name} needs no sign-in details. FormSocial prepares the post and you post it by hand.`);
    this.open(this.list.querySelector<HTMLInputElement>('input'));
    return new Promise((r) => { this.done = r; });
  }

  private async submit(): Promise<void> {
    if (!this.account) return;
    const body: Record<string, string> = {};
    for (const i of Array.from(this.list.querySelectorAll<HTMLInputElement>('input'))) if (i.value.trim()) body[i.dataset.name as string] = i.value.trim();
    if (!Object.keys(body).length) { setText(this.msg, 'Paste at least one value, or press Cancel.'); setHidden(this.msg, false); return; }
    this.save.disabled = true;
    try {
      const out = await act.credential(this.account.id, body);
      for (const i of Array.from(this.list.querySelectorAll<HTMLInputElement>('input'))) i.value = '';
      const d = this.done;
      this.done = null;
      this.close();
      d?.(out.account);
    } catch (e) {
      setText(this.msg, `The details were not saved. ${sentence(e)}`);
      setHidden(this.msg, false);
      this.save.disabled = false;
    }
  }
}

export interface PublishItem { platform: string; handle: string; text: string }

export class PublishConfirm extends Dialog {
  private readonly text = el('<p class="fs-note"></p>');
  private readonly list = el('<div class="fs-list fs-pub-confirm-list"></div>');
  private readonly ok: HTMLButtonElement;
  private done: ((v: boolean) => void) | null = null;

  constructor() {
    super('Publish?', 520);
    this.body.append(this.text, this.list);
    this.button('Cancel', 'ghost', () => this.finish(false));
    this.ok = this.button('Publish', 'primary', () => this.finish(true));
    this.onClose = () => this.finish(false);
  }

  ask(items: PublishItem[], dryAll: boolean): Promise<boolean> {
    const one = items.length === 1 ? items[0] : null;
    this.setTitle(one ? `Publish to ${one.platform}?` : `Publish ${items.length} texts?`);
    setText(this.text, dryAll
      ? 'Dry run is on in Settings, so nothing is posted. FormSocial only tries each step.'
      : one ? `This posts for real on ${one.platform} as ${one.handle}. It cannot be taken back from here.` : 'Each of these posts for real. They cannot be taken back from here.');
    const paint = (n: HTMLElement, x: PublishItem): void => { setText(q(n, '.fs-row-title'), `${x.platform} as ${x.handle}`); setText(q(n, '.fs-row-sub'), `"${short(x.text, 80)}"`); };
    patchList(this.list, items.map((x, i) => ({ ...x, k: String(i) })), {
      key: (x) => x.k,
      create: (x) => { const n = el(`<div class="fs-row"><span class="fs-row-icon">${icon('send', 14)}</span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span></span></div>`); paint(n, x); return n; },
      update: paint,
    });
    setText(this.ok, dryAll ? 'Try it' : one ? `Publish to ${one.platform}` : `Publish ${items.length}`);
    this.open(this.ok);
    return new Promise((r) => { this.done = r; });
  }

  private finish(v: boolean): void {
    const d = this.done;
    this.done = null;
    if (this.isOpen) this.close();
    d?.(v);
  }
}

let accountDlg: AccountDialog | null = null;
let credDlg: CredentialDialog | null = null;
let pubDlg: PublishConfirm | null = null;
export const accountDialog = (): AccountDialog => (accountDlg ??= new AccountDialog());
export const credentialDialog = (): CredentialDialog => (credDlg ??= new CredentialDialog());
export const publishConfirm = (): PublishConfirm => (pubDlg ??= new PublishConfirm());
