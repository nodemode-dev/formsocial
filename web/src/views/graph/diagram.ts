import { el, patchList, q, setClass, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { KIND_ICON, STEP_STATE, TRIGGER_ICON, type Step, type StepKind } from './data';

export const TRIGGER_ID = '__trigger';
const W = 160;
const H = 58;
const GX = 32;
const GY = 14;
const PAD = 14;
const STATES = ['pending', 'running', 'done', 'failed', 'skipped'];

interface Node { id: string; col: number; row: number; name: string; sub: string; icon: string }

export function depths(steps: Step[]): Map<string, number> {
  const byId = new Map(steps.map((s) => [s.id, s]));
  const memo = new Map<string, number>();
  const walk = (id: string, seen: Set<string>): number => {
    const m = memo.get(id);
    if (m !== undefined) return m;
    const s = byId.get(id);
    if (!s || seen.has(id)) return -1;
    seen.add(id);
    let d = 0;
    for (const n of s.needs) if (byId.has(n)) d = Math.max(d, walk(n, seen) + 1);
    seen.delete(id);
    memo.set(id, d);
    return d;
  };
  for (const s of steps) walk(s.id, new Set());
  return memo;
}

export class Diagram {
  readonly root: HTMLElement;
  private readonly canvas: HTMLElement;
  private readonly svg: SVGSVGElement;
  private readonly layer: HTMLElement;
  private nodes: Node[] = [];
  private selected = TRIGGER_ID;

  constructor(private readonly onSelect: (id: string) => void) {
    this.root = el(`<div class="fs-graph-scroll" role="group" aria-label="Recipe steps"><div class="fs-graph-canvas"><svg class="fs-graph-edges" aria-hidden="true" focusable="false"></svg><div class="fs-graph-layer"></div></div></div>`);
    this.canvas = q(this.root, '.fs-graph-canvas');
    this.svg = q<SVGSVGElement>(this.root, 'svg');
    this.layer = q(this.root, '.fs-graph-layer');
    this.layer.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('.fs-graph-node');
      if (b?.dataset.key) this.onSelect(b.dataset.key);
    });
    this.layer.addEventListener('keydown', (e) => this.key(e));
  }

  setGraph(trigger: { kind: string; title: string }, steps: Step[], kinds: StepKind[]): void {
    const d = depths(steps);
    const cols = new Map<number, number>();
    const nodes: Node[] = [{ id: TRIGGER_ID, col: 0, row: 0, name: trigger.title || 'Trigger', sub: 'Trigger', icon: TRIGGER_ICON[trigger.kind] ?? 'play' }];
    for (const s of steps) {
      const col = (d.get(s.id) ?? 0) + 1;
      const row = cols.get(col) ?? 0;
      cols.set(col, row + 1);
      const title = kinds.find((k) => k.kind === s.kind)?.title ?? s.kind;
      nodes.push({ id: s.id, col, row, name: s.name || s.id, sub: title === (s.name || s.id) ? s.id : title, icon: KIND_ICON[s.kind] ?? 'info' });
    }
    this.nodes = nodes;
    const ncols = Math.max(1, ...nodes.map((n) => n.col + 1));
    const nrows = Math.max(1, ...nodes.map((n) => n.row + 1));
    const width = PAD * 2 + ncols * W + (ncols - 1) * GX;
    const height = PAD * 2 + nrows * H + (nrows - 1) * GY;
    this.canvas.style.width = `${width}px`;
    this.canvas.style.height = `${height}px`;
    this.svg.setAttribute('width', String(width));
    this.svg.setAttribute('height', String(height));
    this.svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    const pos = new Map(nodes.map((n) => [n.id, { x: PAD + n.col * (W + GX), y: PAD + n.row * (H + GY) }]));
    const paths: string[] = [];
    for (const s of steps) {
      const to = pos.get(s.id);
      if (!to) continue;
      const from = s.needs.filter((n) => pos.has(n));
      for (const f of from.length ? from : [TRIGGER_ID]) {
        const a = pos.get(f);
        if (!a) continue;
        const x1 = a.x + W, y1 = a.y + H / 2, x2 = to.x, y2 = to.y + H / 2;
        const back = x2 <= x1;
        const c = back ? 60 : Math.max(20, (x2 - x1) / 2);
        paths.push(`<path class="fs-graph-edge${back ? ' is-back' : ''}" data-from="${f}" data-to="${s.id}" d="M${x1} ${y1} C${x1 + c} ${y1} ${x2 - c} ${y2} ${x2} ${y2}"/>`);
        paths.push(`<circle class="fs-graph-port" cx="${x2}" cy="${y2}" r="3"/>`);
      }
    }
    const html = paths.join('');
    if (this.svg.dataset.key !== html) {
      this.svg.dataset.key = html;
      const t = document.createElement('template');
      t.innerHTML = `<svg>${html}</svg>`;
      this.svg.replaceChildren(...Array.from(t.content.firstElementChild?.childNodes ?? []));
    }
    patchList(this.layer, nodes, {
      key: (n) => n.id,
      create: () => el(`<button class="fs-graph-node" type="button" tabindex="-1"><span class="fs-graph-node-icon"></span><span class="fs-graph-node-text"><span class="fs-graph-node-name"></span><span class="fs-graph-node-sub"></span></span><span class="fs-graph-node-dot" aria-hidden="true"></span></button>`),
      update: () => undefined,
    });
    for (const n of nodes) {
      const b = this.layer.querySelector<HTMLElement>(`[data-key="${CSS.escape(n.id)}"]`);
      const p = pos.get(n.id);
      if (!b || !p) continue;
      if (b.style.left !== `${p.x}px`) b.style.left = `${p.x}px`;
      if (b.style.top !== `${p.y}px`) b.style.top = `${p.y}px`;
      const ic = q(b, '.fs-graph-node-icon');
      if (ic.dataset.icon !== n.icon) { ic.dataset.icon = n.icon; ic.innerHTML = icon(n.icon, 16); }
      setText(q(b, '.fs-graph-node-name'), n.name);
      setText(q(b, '.fs-graph-node-sub'), n.sub);
      setClass(b, 'is-trigger', n.id === TRIGGER_ID);
    }
    if (!nodes.some((n) => n.id === this.selected)) this.selected = TRIGGER_ID;
    this.paintSelection();
  }

  select(id: string): void { this.selected = id; this.paintSelection(); }

  focusSelected(): void { this.nodeEl(this.selected)?.focus(); }

  setStates(states: Map<string, string> | null): void {
    for (const b of Array.from(this.layer.children) as HTMLElement[]) {
      const id = b.dataset.key ?? '';
      const st = id === TRIGGER_ID ? (states ? 'done' : '') : states?.get(id) ?? (states ? 'pending' : '');
      for (const s of STATES) setClass(b, `is-${s}`, st === s);
      const node = this.nodes.find((n) => n.id === id);
      setTitle(b, node ? `${node.name}${st && id !== TRIGGER_ID ? `: ${STEP_STATE[st] ?? st}` : ''}` : '');
    }
  }

  setProblems(ids: Set<string>): void {
    for (const b of Array.from(this.layer.children) as HTMLElement[]) setClass(b, 'is-problem', ids.has(b.dataset.key ?? ''));
  }

  private nodeEl(id: string): HTMLElement | null { return this.layer.querySelector<HTMLElement>(`[data-key="${CSS.escape(id)}"]`); }

  private paintSelection(): void {
    for (const b of Array.from(this.layer.children) as HTMLElement[]) {
      const on = b.dataset.key === this.selected;
      setClass(b, 'is-selected', on);
      if (b.getAttribute('aria-pressed') !== String(on)) b.setAttribute('aria-pressed', String(on));
      const ti = on ? '0' : '-1';
      if (b.getAttribute('tabindex') !== ti) b.setAttribute('tabindex', ti);
    }
  }

  private key(e: KeyboardEvent): void {
    if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key)) return;
    const cur = this.nodes.find((n) => n.id === (document.activeElement as HTMLElement | null)?.dataset.key) ?? this.nodes.find((n) => n.id === this.selected);
    if (!cur) return;
    e.preventDefault();
    let next: Node | undefined;
    if (e.key === 'Home') next = this.nodes[0];
    else if (e.key === 'End') next = this.nodes[this.nodes.length - 1];
    else if (e.key === 'ArrowUp' || e.key === 'ArrowDown') next = this.nodes.find((n) => n.col === cur.col && n.row === cur.row + (e.key === 'ArrowDown' ? 1 : -1));
    else {
      const col = cur.col + (e.key === 'ArrowRight' ? 1 : -1);
      const inCol = this.nodes.filter((n) => n.col === col);
      next = inCol.sort((a, b) => Math.abs(a.row - cur.row) - Math.abs(b.row - cur.row))[0];
    }
    if (!next) return;
    this.onSelect(next.id);
    this.nodeEl(next.id)?.focus();
  }
}
