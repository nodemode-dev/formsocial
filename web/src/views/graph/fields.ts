import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, escapeHtml, patchList, q, setDisabled, setHidden, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { OUTPUT_KEYS, POST_KEYS, TRIGGER_KEYS, type Field, type Graph } from './data';
import { catalog } from './store';

const STATUSES = ['draft', 'in_review', 'approved', 'scheduled', 'published', 'archived'];
const LONG = new Set(['caption', 'message', 'text', 'note']);

export interface FieldCtx { stepKind: string; scope: 'step' | 'trigger' }

function options(field: string, fc: FieldCtx): Array<[string, string]> | null {
  if (field === 'platform') return [['', 'Choose a platform'], ...catalog.connectors.map((c): [string, string] => [c.platform, c.name])];
  if (field === 'account_id') return [['', 'The platform\'s default account'], ...catalog.accounts.map((a): [string, string] => [a.id, `${a.label || a.handle} (${catalog.connectors.find((c) => c.platform === a.platform)?.name ?? a.platform})`])];
  if (field === 'hook_id') {
    const outbound = fc.scope === 'step' && fc.stepKind === 'webhook';
    const list = outbound ? catalog.hooksOut.map((h): [string, string] => [h.id, h.name]) : catalog.hooksIn.map((h): [string, string] => [h.id, `${h.name} (${h.kind})`]);
    return [['', fc.scope === 'trigger' ? 'Any incoming hook' : outbound ? 'Choose an outgoing webhook' : 'Choose an incoming hook'], ...list];
  }
  if (field === 'hook_kind') return [['', 'Any kind'], ['generic', 'Generic'], ['github', 'GitHub']];
  if (field === 'reviewer_id') return [['', 'Choose a person'], ...catalog.people.map((p): [string, string] => [p.id, p.display || p.name])];
  if (field === 'dry_run') return [['', 'Follow the Publishing setting'], ['yes', 'Yes, prepare without posting'], ['no', 'No, really post']];
  if (field === 'status' && fc.stepKind === 'set_status') return [['', 'Choose a status'], ...STATUSES.map((s): [string, string] => [s, s.replace('_', ' ')])];
  return null;
}

export function placeholdersFor(graph: Graph, triggerKind: string, stepId: string | null): string[] {
  const out = POST_KEYS.map((k) => `post.${k}`);
  for (const k of TRIGGER_KEYS[triggerKind] ?? []) out.push(`trigger.${k}`);
  if (triggerKind === 'hook.received') out.push('trigger.action', 'trigger.release.name', 'trigger.release.tag_name');
  if (stepId) {
    const byId = new Map(graph.steps.map((s) => [s.id, s]));
    const seen = new Set<string>();
    const walk = (id: string): void => {
      for (const n of byId.get(id)?.needs ?? []) {
        if (seen.has(n) || n === stepId) continue;
        seen.add(n);
        walk(n);
      }
    };
    walk(stepId);
    for (const id of seen) for (const k of OUTPUT_KEYS[byId.get(id)?.kind ?? ''] ?? []) out.push(`steps.${id}.${k}`);
  }
  out.push('run.id', 'recipe.id', 'recipe.name');
  return out;
}

export class PlaceholderPop {
  private readonly pop = el('<div class="fs-pop fs-graph-ph" role="menu" hidden><div class="fs-pop-head">Insert a placeholder</div><div class="fs-graph-ph-list"></div></div>');
  private target: HTMLInputElement | HTMLTextAreaElement | null = null;
  private anchor: HTMLElement | null = null;

  constructor() {
    (document.getElementById('overlay-root') ?? document.body).append(this.pop);
    const list = q(this.pop, '.fs-graph-ph-list');
    list.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-ph]');
      if (b?.dataset.ph) this.insert(b.dataset.ph);
    });
    this.pop.addEventListener('keydown', (e) => {
      const items = Array.from(list.querySelectorAll<HTMLElement>('button'));
      const at = items.indexOf(document.activeElement as HTMLElement);
      if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); this.close(true); }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); items[(at + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus(); }
    });
    document.addEventListener('pointerdown', (e) => { if (!this.pop.hidden && !this.pop.contains(e.target as Node) && e.target !== this.anchor) this.close(false); }, true);
  }

  open(anchor: HTMLElement, target: HTMLInputElement | HTMLTextAreaElement, names: string[]): void {
    this.anchor = anchor;
    this.target = target;
    const list = q(this.pop, '.fs-graph-ph-list');
    patchList(list, names, {
      key: (n) => n,
      create: (n) => el(`<button class="fs-graph-ph-item fs-mono" type="button" role="menuitem" data-ph="${escapeHtml(n)}">{{${escapeHtml(n)}}}</button>`),
      update: () => undefined,
    });
    setHidden(this.pop, false);
    const r = anchor.getBoundingClientRect();
    const h = this.pop.offsetHeight, w = this.pop.offsetWidth;
    this.pop.style.left = `${Math.round(Math.max(4, Math.min(r.right - w, window.innerWidth - w - 4)))}px`;
    this.pop.style.top = `${Math.round(r.bottom + 4 + h <= window.innerHeight - 4 ? r.bottom + 4 : Math.max(4, r.top - 4 - h))}px`;
    list.querySelector<HTMLElement>('button')?.focus();
  }

  close(refocus: boolean): void {
    if (this.pop.hidden) return;
    setHidden(this.pop, true);
    if (refocus) this.anchor?.focus();
  }

  private insert(name: string): void {
    const t = this.target;
    this.close(false);
    if (!t) return;
    const text = `{{${name}}}`;
    const a = t.selectionStart ?? t.value.length, b = t.selectionEnd ?? a;
    t.value = t.value.slice(0, a) + text + t.value.slice(b);
    t.focus();
    t.setSelectionRange(a + text.length, a + text.length);
    t.dispatchEvent(new Event('input', { bubbles: true }));
  }
}

export interface FieldItem { key: string; field: Field; ctx: FieldCtx }

export function buildField(item: FieldItem): HTMLElement {
  const f = item.field;
  const opts = options(f.name, item.ctx);
  const req = f.filled_by === 'required';
  const r = el(`<div class="fs-graph-field"><label class="fs-graph-field-label"><span></span>${req ? '<span class="fs-graph-req">needed</span>' : ''}</label><div class="fs-graph-field-ctl"></div><p class="fs-note fs-graph-field-help"></p><p class="fs-note is-error fs-graph-field-err" hidden></p></div>`);
  setText(q(r, '.fs-graph-field-label span'), f.label);
  setText(q(r, '.fs-graph-field-help'), f.help);
  const ctl = q(r, '.fs-graph-field-ctl');
  const id = `fs-graph-f-${item.key.replace(/[^\w-]/g, '-')}`;
  q(r, 'label').setAttribute('for', id);
  if (opts) {
    const sel = el<HTMLSelectElement>('<select></select>');
    sel.id = id;
    sel.dataset.field = f.name;
    sel.setAttribute('aria-label', f.label);
    ctl.append(sel);
    fillOptions(sel, opts);
    enhanceSelect(sel);
  } else {
    const input = el<HTMLInputElement | HTMLTextAreaElement>(LONG.has(f.name) ? '<textarea class="fs-input" rows="3" spellcheck="true"></textarea>' : '<input class="fs-input" type="text" spellcheck="false">');
    input.id = id;
    input.dataset.field = f.name;
    const ph = el<HTMLButtonElement>(`<button class="fs-icon-btn is-sm fs-graph-ph-btn" type="button" aria-label="Insert a placeholder" title="Insert a placeholder" data-ph-for="${escapeHtml(f.name)}">${icon('plus', 14)}</button>`);
    ctl.append(input, ph);
    if (f.name === 'platforms') {
      const chips = el('<div class="fs-graph-chips" role="group" aria-label="Pick platforms"></div>');
      chips.dataset.chipsFor = f.name;
      ctl.after(chips);
    }
  }
  return r;
}

function fillOptions(sel: HTMLSelectElement, opts: Array<[string, string]>): void {
  const key = opts.map((o) => o.join('=')).join('|');
  if (sel.dataset.opts === key) return;
  sel.dataset.opts = key;
  const cur = sel.value;
  sel.replaceChildren(...opts.map(([v, label]) => { const o = document.createElement('option'); o.value = v; o.textContent = label; return o; }));
  sel.value = cur;
}

export function updateField(node: HTMLElement, item: FieldItem, value: string, owner: boolean, problem: string): void {
  const sel = node.querySelector<HTMLSelectElement>('select[data-field]');
  if (sel) {
    const opts = options(item.field.name, item.ctx) ?? [];
    if (value && !opts.some(([v]) => v === value)) opts.push([value, `${value} (not found)`]);
    fillOptions(sel, opts);
    if (sel.value !== value) sel.value = value;
    setDisabled(sel, !owner);
  }
  const input = node.querySelector<HTMLInputElement | HTMLTextAreaElement>('.fs-input[data-field]');
  if (input) {
    if (input.value !== value && document.activeElement !== input) input.value = value;
    input.readOnly = !owner;
    const ph = node.querySelector<HTMLButtonElement>('.fs-graph-ph-btn');
    if (ph) setDisabled(ph, !owner);
  }
  const chips = node.querySelector<HTMLElement>('[data-chips-for]');
  if (chips) {
    const picked = new Set(value.split(',').map((s) => s.trim()).filter(Boolean));
    const all: Array<[string, string]> = [['all', 'Everywhere it fits'], ...catalog.connectors.map((c): [string, string] => [c.platform, c.name])];
    patchList(chips, all, {
      key: (c) => c[0],
      create: (c) => { const b = el<HTMLButtonElement>('<button class="fs-chip fs-graph-chip" type="button" aria-pressed="false"></button>'); b.dataset.chip = c[0]; setText(b, c[1]); return b; },
      update: () => undefined,
    });
    for (const b of Array.from(chips.children) as HTMLButtonElement[]) {
      const on = picked.has(b.dataset.chip ?? '');
      if (b.getAttribute('aria-pressed') !== String(on)) b.setAttribute('aria-pressed', String(on));
      setDisabled(b, !owner);
    }
  }
  const err = q(node, '.fs-graph-field-err');
  setText(err, problem);
  setHidden(err, !problem);
}

export function toggleChip(value: string, chip: string): string {
  const list = value.split(',').map((s) => s.trim()).filter(Boolean);
  if (chip === 'all') return list.includes('all') ? '' : 'all';
  const rest = list.filter((x) => x !== 'all');
  return (rest.includes(chip) ? rest.filter((x) => x !== chip) : [...rest, chip]).join(',');
}
