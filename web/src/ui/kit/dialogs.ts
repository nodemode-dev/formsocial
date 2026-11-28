import { el, q, setText } from './dom';
import { icon } from './icons';

let openCount = 0;
export const anyDialogOpen = (): boolean => openCount > 0;

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]):not(.fs-dd-native), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function focusables(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter((n) => !n.closest('[hidden]') && n.getClientRects().length > 0);
}

export function trapTab(root: HTMLElement, e: KeyboardEvent): void {
  if (e.key !== 'Tab') return;
  const list = focusables(root);
  const first = list[0], last = list[list.length - 1];
  if (!first || !last) { e.preventDefault(); return; }
  const at = document.activeElement;
  if (e.shiftKey && (at === first || !root.contains(at))) { e.preventDefault(); last.focus(); }
  else if (!e.shiftKey && (at === last || !root.contains(at))) { e.preventDefault(); first.focus(); }
}

export class Dialog {
  readonly scrim: HTMLElement;
  readonly frame: HTMLElement;
  readonly body: HTMLElement;
  readonly foot: HTMLElement;
  private readonly titleEl: HTMLElement;
  private lastFocus: HTMLElement | null = null;
  onClose: (() => void) | null = null;

  constructor(title: string, width = 440) {
    this.scrim = el(`<div class="fs-scrim" hidden><div class="fs-dialog" role="dialog" aria-modal="true" tabindex="-1"><div class="fs-dialog-head"><span class="fs-dialog-title"></span><button class="fs-icon-btn" type="button" data-close title="Close" aria-label="Close">${icon('close', 16)}</button></div><div class="fs-dialog-body"></div><div class="fs-dialog-foot"></div></div></div>`);
    this.frame = q<HTMLElement>(this.scrim, '.fs-dialog');
    this.frame.style.setProperty('--fs-dialog-w', `${width}px`);
    this.titleEl = q(this.scrim, '.fs-dialog-title');
    this.titleEl.id = `fs-dlg-${Math.random().toString(36).slice(2, 9)}`;
    this.frame.setAttribute('aria-labelledby', this.titleEl.id);
    this.body = q(this.scrim, '.fs-dialog-body');
    this.foot = q(this.scrim, '.fs-dialog-foot');
    setText(this.titleEl, title);
    q(this.scrim, '[data-close]').addEventListener('click', () => this.close());
    this.scrim.addEventListener('pointerdown', (e) => { if (e.target === this.scrim) this.close(); });
    this.scrim.addEventListener('keydown', (e) => {
      e.stopPropagation();
      if (e.key === 'Escape') { e.preventDefault(); this.close(); return; }
      trapTab(this.frame, e);
    });
    document.getElementById('overlay-root')?.appendChild(this.scrim);
  }

  get isOpen(): boolean { return !this.scrim.hidden; }
  setTitle(title: string): void { setText(this.titleEl, title); }

  open(focus?: HTMLElement | null): void {
    if (this.isOpen) return;
    this.lastFocus = document.activeElement as HTMLElement | null;
    document.getElementById('overlay-root')?.appendChild(this.scrim);
    this.scrim.hidden = false;
    openCount += 1;
    const preferred = focus ?? this.scrim.querySelector<HTMLElement>('.fs-dialog-body input, .fs-dialog-body select:not(.fs-dd-native), .fs-dialog-body textarea, .fs-btn-primary:not(:disabled)');
    preferred?.focus();
    if (!this.scrim.contains(document.activeElement)) this.frame.focus();
  }

  close(): void {
    if (!this.isOpen) return;
    this.scrim.hidden = true;
    openCount -= 1;
    this.onClose?.();
    if (this.scrim.contains(document.activeElement)) (document.activeElement as HTMLElement).blur();
    this.lastFocus?.focus?.();
  }

  button(label: string, kind: '' | 'primary' | 'ghost' | 'danger', run: () => void): HTMLButtonElement {
    const b = el<HTMLButtonElement>(`<button class="fs-btn${kind ? ` fs-btn-${kind}` : ''}" type="button"></button>`);
    b.textContent = label;
    b.addEventListener('click', run);
    this.foot.appendChild(b);
    return b;
  }

  field(label: string, control: HTMLElement): HTMLElement {
    const row = el('<label class="fs-field"><span></span></label>');
    setText(q(row, 'span'), label);
    row.appendChild(control);
    this.body.appendChild(row);
    return row;
  }
}

class Confirm extends Dialog {
  private readonly text = el('<p class="fs-note fs-dlg-text"></p>');
  private readonly ok: HTMLButtonElement;
  private resolve: ((v: boolean) => void) | null = null;
  constructor() {
    super('Confirm', 420);
    this.body.appendChild(this.text);
    this.button('Cancel', 'ghost', () => this.finish(false));
    this.ok = this.button('OK', 'primary', () => this.finish(true));
    this.onClose = () => this.finish(false);
  }
  ask(title: string, text: string, okLabel: string, danger: boolean): Promise<boolean> {
    this.setTitle(title);
    setText(this.text, text);
    setText(this.ok, okLabel);
    this.ok.className = danger ? 'fs-btn fs-btn-danger' : 'fs-btn fs-btn-primary';
    this.open(this.ok);
    return new Promise((r) => { this.resolve = r; });
  }
  private finish(v: boolean): void {
    const r = this.resolve;
    this.resolve = null;
    if (this.isOpen) this.close();
    r?.(v);
  }
}

export interface PromptOptions { label?: string; okLabel?: string; placeholder?: string; type?: 'text' | 'password'; note?: string }

class Prompt extends Dialog {
  private readonly input = el<HTMLInputElement>('<input class="fs-input" type="text" spellcheck="false">');
  private readonly labelEl: HTMLElement;
  private readonly noteEl = el('<p class="fs-note"></p>');
  private readonly ok: HTMLButtonElement;
  private resolve: ((v: string | null) => void) | null = null;
  constructor() {
    super('Name', 420);
    this.labelEl = q(this.field('Name', this.input), 'span');
    this.body.appendChild(this.noteEl);
    this.button('Cancel', 'ghost', () => this.finish(null));
    this.ok = this.button('OK', 'primary', () => this.finish(this.input.value.trim() || null));
    this.input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); this.ok.click(); } });
    this.onClose = () => this.finish(null);
  }
  ask(title: string, value: string, o: PromptOptions): Promise<string | null> {
    this.setTitle(title);
    setText(this.labelEl, o.label ?? 'Name');
    setText(this.ok, o.okLabel ?? 'OK');
    setText(this.noteEl, o.note ?? '');
    this.noteEl.hidden = !o.note;
    this.input.type = o.type ?? 'text';
    this.input.placeholder = o.placeholder ?? '';
    this.input.value = value;
    this.open(this.input);
    this.input.select();
    return new Promise((r) => { this.resolve = r; });
  }
  private finish(v: string | null): void {
    const r = this.resolve;
    this.resolve = null;
    if (this.isOpen) this.close();
    r?.(v);
  }
}

let confirmDialog: Confirm | null = null;
let promptDialog: Prompt | null = null;

export function confirmAction(title: string, text: string, okLabel = 'OK', danger = false): Promise<boolean> {
  confirmDialog ??= new Confirm();
  return confirmDialog.ask(title, text, okLabel, danger);
}

export function promptText(title: string, value = '', opts: PromptOptions = {}): Promise<string | null> {
  promptDialog ??= new Prompt();
  return promptDialog.ask(title, value, opts);
}
