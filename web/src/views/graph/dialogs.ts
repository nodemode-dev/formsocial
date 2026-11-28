import type { Post } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { copyText, errText, otherApi } from './data';
import { catalog } from './store';

export class RunDialog extends Dialog {
  private readonly sel = el<HTMLSelectElement>('<select aria-label="Post"></select>');
  private readonly msg = el('<p class="fs-note"></p>');
  private readonly ok: HTMLButtonElement;
  private resolve: ((v: string | null) => void) | null = null;

  constructor() {
    super('Run this recipe now', 480);
    const box = el('<div class="fs-graph-grow"></div>');
    box.append(this.sel);
    this.field('Post', box);
    enhanceSelect(this.sel, { search: 'Find a post' });
    this.body.append(this.msg);
    this.button('Cancel', 'ghost', () => this.finish(null));
    this.ok = this.button('Run now', 'primary', () => this.finish(this.sel.value === '__none' ? '' : this.sel.value));
    this.onClose = () => this.finish(null);
  }

  async ask(name: string, allowNone: boolean): Promise<string | null> {
    this.setTitle(`Run "${name}" now`);
    setText(this.msg, 'Reading the approved and scheduled posts...');
    this.sel.replaceChildren();
    setDisabled(this.ok, true);
    const p = new Promise<string | null>((r) => { this.resolve = r; });
    this.open(this.sel.nextElementSibling as HTMLElement | null);
    let posts: Post[] = [];
    try {
      const [a, s] = await Promise.all([otherApi.posts('approved'), otherApi.posts('scheduled')]);
      posts = [...a, ...s];
    } catch (e) { setText(this.msg, errText(e, 'The posts could not be read. Close this and try again.')); }
    const opt = (v: string, label: string): HTMLOptionElement => { const o = document.createElement('option'); o.value = v; o.textContent = label; return o; };
    const nodes: HTMLOptionElement[] = [];
    if (allowNone) nodes.push(opt('__none', 'No post'));
    for (const x of posts) nodes.push(opt(x.id, `${x.title || 'Untitled post'} (${x.status})`));
    this.sel.replaceChildren(...nodes);
    if (nodes[0]) this.sel.value = nodes[0].value;
    if (posts.length || allowNone) setText(this.msg, allowNone ? 'This recipe can run without a post. Pick one if its steps should work on it.' : 'Only approved and scheduled posts are listed.');
    else if (!this.msg.textContent?.startsWith('The posts')) setText(this.msg, 'There is no approved or scheduled post yet, and this recipe needs one. Approve a post first.');
    setDisabled(this.ok, nodes.length === 0);
    return p;
  }

  private finish(v: string | null): void {
    const r = this.resolve;
    this.resolve = null;
    if (this.isOpen) this.close();
    r?.(v);
  }
}

export class SecretDialog extends Dialog {
  private readonly code = el('<code class="fs-graph-code fs-mono"></code>');
  private readonly copied = el('<p class="fs-note"></p>');

  constructor() {
    super('Your new secret', 520);
    const line = el('<div class="fs-graph-inline"></div>');
    const copy = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button">${icon('copy', 14)}Copy</button>`);
    line.append(this.code, copy);
    this.body.append(el('<p class="fs-note">This is the only time the secret is shown. Copy it now and keep it where the other side checks signatures. FormSocial keeps it sealed and never shows it again.</p>'), line, this.copied);
    copy.addEventListener('click', () => void copyText(this.code.textContent ?? '').then((ok) => setText(this.copied, ok ? 'Copied.' : 'It could not be copied. Select it and copy by hand.')));
    this.button('Done', 'primary', () => this.close());
    this.onClose = () => { setText(this.code, ''); };
  }

  show(title: string, secret: string): void {
    this.setTitle(title);
    setText(this.code, secret);
    setText(this.copied, '');
    this.open(q(this.body, 'button'));
  }
}

export class EventDialog extends Dialog {
  private readonly help = el('<p class="fs-note"></p>');
  private readonly pre = el('<pre class="fs-graph-log fs-mono"></pre>');

  constructor() {
    super('Event', 560);
    this.body.append(this.help, el('<div class="fs-graph-sub">Example of what is sent in data</div>'), this.pre);
    this.button('Close', 'primary', () => this.close());
  }

  show(name: string): void {
    const ev = catalog.events.find((e) => e.name === name);
    this.setTitle(name === '*' ? 'Every event' : name);
    setText(this.help, name === '*' ? 'The hook gets every event, including ones added in later versions.' : ev?.help ?? 'No help for this event.');
    setText(this.pre, ev ? JSON.stringify(ev.example, null, 2) : '');
    setHidden(this.pre, !ev);
    this.open(null);
  }
}

export class NewHookDialog extends Dialog {
  private readonly name = el<HTMLInputElement>('<input class="fs-input" type="text" maxlength="80" placeholder="Our team chat">');
  private readonly url = el<HTMLInputElement>('<input class="fs-input is-mono" type="url" spellcheck="false" placeholder="https://example.com/formsocial">');
  private readonly kind = el<HTMLSelectElement>('<select aria-label="Kind"><option value="generic">Generic (signed by FormSocial\'s rules)</option><option value="github">GitHub</option></select>');
  private readonly events = el('<div class="fs-graph-chips" role="group" aria-label="Events"></div>');
  private readonly msg = el('<p class="fs-note"></p>');
  private readonly urlRow: HTMLElement;
  private readonly kindRow: HTMLElement;
  private readonly evRow: HTMLElement;
  private readonly ok: HTMLButtonElement;
  private picked = new Set<string>();
  private outbound = true;
  private run: ((v: { name: string; url: string; kind: string; events: string[] }) => Promise<string>) | null = null;

  constructor() {
    super('New outgoing webhook', 540);
    this.field('Name', this.name);
    this.urlRow = this.field('Address', this.url);
    const kbox = el('<div class="fs-graph-grow"></div>');
    kbox.append(this.kind);
    this.kindRow = this.field('Kind', kbox);
    enhanceSelect(this.kind);
    this.evRow = el('<div class="fs-field is-stack is-top"><span>Events</span></div>');
    this.evRow.append(this.events);
    this.body.append(this.evRow, this.msg);
    this.events.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-ev]');
      const v = b?.dataset.ev;
      if (!v) return;
      if (this.picked.has(v)) this.picked.delete(v); else { if (v === '*') this.picked.clear(); else this.picked.delete('*'); this.picked.add(v); }
      this.paintEvents();
    });
    this.button('Cancel', 'ghost', () => this.close());
    this.ok = this.button('Make it', 'primary', () => void this.save());
  }

  ask(outbound: boolean, run: (v: { name: string; url: string; kind: string; events: string[] }) => Promise<string>): void {
    this.outbound = outbound;
    this.run = run;
    this.setTitle(outbound ? 'New outgoing webhook' : 'New incoming hook');
    setHidden(this.urlRow, !outbound);
    setHidden(this.evRow, !outbound);
    setHidden(this.kindRow, outbound);
    this.name.value = '';
    this.url.value = '';
    this.kind.value = 'generic';
    this.picked = new Set(['post.status', 'publication.done', 'publication.failed', 'run.finished']);
    this.paintEvents();
    setText(this.msg, outbound ? 'FormSocial signs every call with a secret made for this hook. You see the secret once, right after you make it.' : 'You get the address to paste into the sender, and a secret shown once.');
    this.msg.classList.remove('is-error');
    this.open(this.name);
  }

  private paintEvents(): void {
    const all: Array<[string, string]> = [['*', 'Every event'], ...catalog.events.map((e): [string, string] => [e.name, e.name])];
    patchList(this.events, all, {
      key: (x) => x[0],
      create: (x) => { const b = el<HTMLButtonElement>('<button class="fs-chip" type="button" aria-pressed="false"></button>'); b.dataset.ev = x[0]; setText(b, x[1]); return b; },
      update: () => undefined,
    });
    for (const b of Array.from(this.events.children) as HTMLElement[]) {
      const on = this.picked.has(b.dataset.ev ?? '');
      b.setAttribute('aria-pressed', String(on));
      b.title = catalog.events.find((e) => e.name === b.dataset.ev)?.help ?? 'Every event, including ones added later';
    }
  }

  private async save(): Promise<void> {
    if (!this.run) return;
    const name = this.name.value.trim();
    if (!name) { setText(this.msg, 'Give the hook a name.'); this.msg.classList.add('is-error'); this.name.focus(); return; }
    setDisabled(this.ok, true);
    const why = await this.run({ name, url: this.url.value.trim(), kind: this.kind.value, events: [...this.picked] });
    setDisabled(this.ok, false);
    if (!why) { this.close(); return; }
    setText(this.msg, why);
    this.msg.classList.add('is-error');
    if (this.outbound && /address|url|https/i.test(why)) this.url.focus();
  }
}

let runDlg: RunDialog | null = null;
let secretDlg: SecretDialog | null = null;
let eventDlg: EventDialog | null = null;
let hookDlg: NewHookDialog | null = null;
export const dialogs = {
  run: () => (runDlg ??= new RunDialog()),
  secret: () => (secretDlg ??= new SecretDialog()),
  event: () => (eventDlg ??= new EventDialog()),
  hook: () => (hookDlg ??= new NewHookDialog()),
};
