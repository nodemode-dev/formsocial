import { api } from '../../api/client';
import { ROUTES } from '../../api/types';
import type { PrefsSection, ViewContext } from '../../ui/frame/api';
import { Dialog } from '../../ui/kit/dialogs';
import { el, patchList, q, setDisabled, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { errText, grp, note, say } from './rows';

interface User { id: string; name: string; display: string; role: string }

const initials = (name: string): string => name.trim().split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join('') || '?';

class AddPerson extends Dialog {
  private readonly name = el<HTMLInputElement>('<input class="fs-input" type="text" autocomplete="off" spellcheck="false" placeholder="ana">');
  private readonly display = el<HTMLInputElement>('<input class="fs-input" type="text" autocomplete="off" placeholder="Ana Lopes">');
  private readonly pass = el<HTMLInputElement>('<input class="fs-input" type="password" autocomplete="new-password">');
  private readonly msg = el('<p class="fs-note"></p>');
  private readonly ok: HTMLButtonElement;
  private done: (() => void) | null = null;

  constructor() {
    super('Add a person', 460);
    this.field('Sign-in name', this.name);
    this.field('Name shown', this.display);
    this.field('Password', this.pass);
    this.body.append(el('<p class="fs-note">Give the person their sign-in name and password yourself. They join as a member: they can write, voice and review, but not change keys, accounts or people.</p>'), this.msg);
    this.button('Cancel', 'ghost', () => this.close());
    this.ok = this.button('Add person', 'primary', () => void this.save());
    this.pass.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); void this.save(); } });
  }

  show(done: () => void): void {
    this.done = done;
    this.name.value = '';
    this.display.value = '';
    this.pass.value = '';
    say(this.msg, '');
    this.open(this.name);
  }

  private async save(): Promise<void> {
    setDisabled(this.ok, true);
    try {
      await api.post(`${ROUTES.auth}/users`, { name: this.name.value.trim(), display: this.display.value.trim(), password: this.pass.value });
      this.close();
      this.done?.();
    } catch (e) { say(this.msg, errText(e), true); } finally { setDisabled(this.ok, false); }
  }
}

export function peopleSection(ctx: ViewContext): PrefsSection {
  const owner = ctx.user.role === 'owner';
  let reload: () => void = () => undefined;
  let dlg: AddPerson | null = null;

  const mount = (root: HTMLElement): void => {
    const g = grp('People who can sign in');
    const list = el('<div class="fs-list"></div>');
    const msg = note('');
    g.append(list, msg);
    if (owner) {
      const add = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button">${icon('plus', 14)}Add a person...</button>`);
      add.addEventListener('click', () => { dlg ??= new AddPerson(); dlg.show(() => { ctx.toast('Person added.'); void loadAll(); }); });
      g.append(add);
    } else g.append(note('Only the owner can add people.'));
    root.append(g);

    const loadAll = async (): Promise<void> => {
      try {
        const out = await api.get<{ users: User[] }>(`${ROUTES.auth}/users`);
        patchList(list, out.users, {
          key: (u) => u.id,
          create: (u) => { const n = el('<div class="fs-row"><span class="fs-row-avatar"></span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-badge"></span></div>'); paint(n, u); return n; },
          update: (n, u) => paint(n, u),
        });
        say(msg, '');
      } catch (e) { say(msg, errText(e), true); }
    };
    const paint = (n: HTMLElement, u: User): void => {
      setText(q(n, '.fs-row-avatar'), initials(u.display || u.name));
      setText(q(n, '.fs-row-title'), `${u.display || u.name}${u.id === ctx.user.user_id ? ' (you)' : ''}`);
      setText(q(n, '.fs-row-sub'), `Signs in as ${u.name}`);
      const b = q(n, '.fs-badge');
      b.dataset.st = u.role === 'owner' ? 'approved' : 'draft';
      setText(b, u.role === 'owner' ? 'Owner' : 'Member');
    };
    reload = () => void loadAll();
    void loadAll();
  };

  return { id: 'people', title: 'People', icon: 'user', order: 60, mount, show: () => reload() };
}
