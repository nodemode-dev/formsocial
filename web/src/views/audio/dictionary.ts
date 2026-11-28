import { api } from '../../api/client';
import { ROUTES, type DictionaryRule } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { el, patchList, q, setChecked, setClass, setDisabled, setHidden, setText, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import type { ToastKind } from '../../ui/kit/toast';
import { errText } from './data';

interface Row extends DictionaryRule { key: string }

let seq = 0;
const nextKey = (): string => `r${++seq}`;

class DictionaryDialog extends Dialog {
  private readonly list = el('<div class="fs-list fs-audio-dict-list"></div>');
  private readonly empty = el('<p class="fs-note">No rules yet. Add one for each brand word ElevenLabs says wrong.</p>');
  private readonly msg = el('<p class="fs-note fs-audio-dict-msg"></p>');
  private readonly save: HTMLButtonElement;
  private rows: Row[] = [];

  constructor(private readonly toast: (t: string, k?: ToastKind) => void) {
    super('Brand pronunciation', 620);
    this.body.append(
      el('<p class="fs-note">Each rule tells ElevenLabs to say a word another way, for example FormAI as "form A I". Saving sends the rules to your ElevenLabs account, and every new take uses them.</p>'),
      el('<div class="fs-audio-dict-head" aria-hidden="true"><span>Find</span><span>Say</span><span>Case</span><span></span></div>'),
      this.list, this.empty, this.msg,
    );
    const add = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button">${icon('plus', 14)}Add a rule</button>`);
    add.addEventListener('click', () => { this.rows.push({ key: nextKey(), find: '', say: '', case_sensitive: false }); this.paint(); this.list.querySelector<HTMLInputElement>('.fs-row:last-child input')?.focus(); });
    this.body.append(add);
    this.button('Cancel', 'ghost', () => this.close());
    this.save = this.button('Save and sync', 'primary', () => void this.store());
    this.list.addEventListener('input', (e) => this.read(e.target as HTMLInputElement));
    this.list.addEventListener('change', (e) => this.read(e.target as HTMLInputElement));
    this.list.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-act="remove"]');
      const key = b?.closest<HTMLElement>('.fs-row')?.dataset.key;
      if (!key) return;
      this.rows = this.rows.filter((r) => r.key !== key);
      this.paint();
    });
  }

  private read(t: HTMLInputElement): void {
    const key = t.closest<HTMLElement>('.fs-row')?.dataset.key;
    const r = this.rows.find((x) => x.key === key);
    if (!r) return;
    if (t.dataset.k === 'find') r.find = t.value;
    if (t.dataset.k === 'say') r.say = t.value;
    if (t.dataset.k === 'case') r.case_sensitive = t.checked;
  }

  async show(): Promise<void> {
    setText(this.msg, 'Reading the rules...');
    this.rows = [];
    this.paint();
    this.open();
    try {
      const out = await api.get<{ rules: DictionaryRule[] }>(`${ROUTES.voice}/dictionary`);
      this.rows = out.rules.map((r) => ({ ...r, key: nextKey() }));
      setText(this.msg, '');
      this.paint();
      this.list.querySelector<HTMLInputElement>('input')?.focus();
    } catch (e) { setText(this.msg, errText(e)); setClass(this.msg, 'is-error', true); }
  }

  private paint(): void {
    patchList(this.list, this.rows, {
      key: (r) => r.key,
      create: (r) => {
        const n = el(`<div class="fs-row fs-audio-dict-row"><input class="fs-input" data-k="find" placeholder="FormAI" aria-label="Word to find" spellcheck="false"><input class="fs-input" data-k="say" placeholder="form A I" aria-label="Say it as" spellcheck="false"><label class="fs-check" title="Match capital letters exactly"><input type="checkbox" data-k="case" aria-label="Case sensitive">Exact</label><button class="fs-icon-btn is-sm" type="button" data-act="remove" aria-label="Remove this rule" title="Remove this rule">${icon('trash', 14)}</button></div>`);
        this.paintRow(n, r);
        return n;
      },
      update: (n, r) => this.paintRow(n, r),
    });
    setHidden(this.empty, this.rows.length > 0);
  }

  private paintRow(n: HTMLElement, r: Row): void {
    setValue(q<HTMLInputElement>(n, '[data-k="find"]'), r.find);
    setValue(q<HTMLInputElement>(n, '[data-k="say"]'), r.say);
    setChecked(q<HTMLInputElement>(n, '[data-k="case"]'), r.case_sensitive);
  }

  private async store(): Promise<void> {
    const rules = this.rows.map(({ find, say, case_sensitive }) => ({ find: find.trim(), say: say.trim(), case_sensitive })).filter((r) => r.find || r.say);
    setDisabled(this.save, true);
    setClass(this.msg, 'is-error', false);
    setText(this.msg, 'Saving...');
    try {
      const out = await api.put<{ rules: DictionaryRule[]; synced: boolean }>(`${ROUTES.voice}/dictionary`, { rules });
      this.toast(out.synced ? `${out.rules.length} ${out.rules.length === 1 ? 'rule' : 'rules'} saved and sent to ElevenLabs.` : 'Rules saved. They go to ElevenLabs once a key is set.');
      setText(this.msg, '');
      this.close();
    } catch (e) {
      setText(this.msg, errText(e));
      setClass(this.msg, 'is-error', true);
    } finally { setDisabled(this.save, false); }
  }
}

let dlg: DictionaryDialog | null = null;

export function openDictionary(toast: (t: string, k?: ToastKind) => void): void {
  dlg ??= new DictionaryDialog(toast);
  void dlg.show();
}
