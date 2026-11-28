import type { Mix, MixLayer, Take } from '../../api/types';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, patchList, q, setChecked, setClass, setDisabled, setHidden, setText, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { errCode, errText, load, secs } from './data';
import type { Hub } from './state';

const KIND_LABEL: Record<string, string> = { voice: 'Voice', sfx: 'Effect', music: 'Music' };
const num = (label: string, unit: string, step: string, k: string): string => `<span class="fs-num" title="${label}"><input type="number" step="${step}" data-k="${k}" aria-label="${label}"><span class="fs-unit">${unit}</span></span>`;

export class Mixer {
  readonly root: HTMLElement;
  private readonly rows: HTMLElement;
  private readonly state: HTMLElement;
  private readonly addSel: HTMLSelectElement;
  private saving = false;
  private again = false;

  constructor(private readonly hub: Hub) {
    this.root = el(`<section class="fs-section fs-audio-mix">
  <div class="fs-section-head"><h2 class="fs-section-title">Mix</h2><span class="fs-note fs-audio-mix-state"></span></div>
  <div class="fs-table fs-audio-mix-table">
    <div class="fs-table-head"><span>Kind</span><span>Take</span><span>Start</span><span>Gain</span><span>Fade in</span><span>Fade out</span><span>Duck</span><span>Loop</span><span></span></div>
    <div class="fs-audio-mix-rows"></div>
  </div>
  <div class="fs-empty is-compact"><span class="fs-empty-title">The mix is empty</span><span class="fs-empty-note">Choose takes for the beats, a sound effect or music, then add them here.</span></div>
  <div class="fs-audio-mix-foot">
    <div class="fs-audio-mix-add"><select aria-label="Take to add to the mix"></select><button class="fs-btn fs-btn-sm" type="button" data-act="add">${icon('plus', 14)}Add to the mix</button></div>
    <label class="fs-field is-stack"><span>Music goes down under the voice by</span>${num('Duck depth', 'dB', '1', 'duck_db')}</label>
    <label class="fs-field is-stack"><span>Target loudness</span>${num('Target loudness', 'LUFS', '0.5', 'target_lufs')}</label>
    <label class="fs-field is-stack"><span>Highest peak</span>${num('Highest peak', 'dB', '0.5', 'peak_db')}</label>
  </div>
  <p class="fs-note">Changes save as you make them. Times are in seconds. Ducking lowers music and effects while someone speaks.</p>
</section>`);
    this.rows = q(this.root, '.fs-audio-mix-rows');
    this.state = q(this.root, '.fs-audio-mix-state');
    this.addSel = q<HTMLSelectElement>(this.root, 'select');
    enhanceSelect(this.addSel, { search: 'Find a take' });
    this.rows.addEventListener('change', (e) => this.edit(e.target as HTMLElement));
    this.rows.addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLElement>('[data-act="remove"]');
      const key = b?.closest<HTMLElement>('.fs-table-row')?.dataset.key;
      const m = this.hub.st.mix;
      if (!key || !m) return;
      m.layers = m.layers.filter((l, i) => this.layerKey(l, i) !== key);
      this.paint();
      void this.save();
    });
    q(this.root, '.fs-audio-mix-foot').addEventListener('change', (e) => {
      const t = e.target as HTMLInputElement;
      const m = this.hub.st.mix;
      const k = t.dataset.k as 'duck_db' | 'target_lufs' | 'peak_db' | undefined;
      if (!m || !k || t.tagName !== 'INPUT') return;
      const v = Number(t.value);
      if (!Number.isFinite(v)) return;
      m[k] = v;
      void this.save();
    });
    q(this.root, '[data-act="add"]').addEventListener('click', () => {
      const m = this.hub.st.mix;
      const t = this.hub.takeById(this.addSel.value);
      if (!m || !t) return;
      const beat = t.beat_id ? this.hub.st.script?.beats.find((b) => b.id === t.beat_id) : undefined;
      m.layers.push({ take_id: t.id, kind: t.kind, start_ms: beat?.start_ms ?? 0, gain_db: t.kind === 'music' ? -8 : 0, fade_in_ms: 0, fade_out_ms: t.kind === 'music' ? 800 : 0, duck: t.kind === 'music', loop: t.kind === 'music' });
      this.paint();
      void this.save();
    });
  }

  private layerKey(l: MixLayer, i: number): string { return `${l.take_id}:${i}`; }

  private edit(t: HTMLElement): void {
    const row = t.closest<HTMLElement>('.fs-table-row');
    const m = this.hub.st.mix;
    if (!row || !m) return;
    const i = m.layers.findIndex((l, n) => this.layerKey(l, n) === row.dataset.key);
    const l = m.layers[i];
    if (!l) return;
    const input = t as HTMLInputElement;
    const k = input.dataset.k ?? '';
    if (k === 'duck' || k === 'loop') l[k] = input.checked;
    else {
      const v = Number(input.value);
      if (!Number.isFinite(v)) return;
      if (k === 'start') l.start_ms = Math.max(0, Math.round(v * 1000));
      if (k === 'gain') l.gain_db = v;
      if (k === 'fin') l.fade_in_ms = Math.max(0, Math.round(v * 1000));
      if (k === 'fout') l.fade_out_ms = Math.max(0, Math.round(v * 1000));
    }
    void this.save();
  }

  private async save(): Promise<void> {
    const m = this.hub.st.mix;
    if (!m) return;
    if (this.saving) { this.again = true; return; }
    this.saving = true;
    setText(this.state, 'Saving...');
    try {
      const saved = await load.saveMix(m);
      const cur = this.hub.st.mix;
      if (cur && cur.post_id === saved.post_id) { cur.id = saved.id; cur.rev = saved.rev; cur.script_id = saved.script_id; }
      setText(this.state, 'Saved');
      setClass(this.state, 'is-error', false);
    } catch (e) {
      setText(this.state, 'Not saved');
      setClass(this.state, 'is-error', true);
      this.hub.ctx.toast(errText(e), 'error');
      if (errCode(e) === 'stale') this.hub.refreshMix();
    } finally {
      this.saving = false;
      if (this.again) { this.again = false; void this.save(); }
    }
  }

  private takeName(t: Take | undefined): string {
    if (!t) return 'A take that is gone';
    if (t.kind === 'voice') {
      const b = this.hub.st.script?.beats.find((x) => x.id === t.beat_id);
      return b ? `Beat ${b.position + 1}: ${b.line}` : 'Voice take';
    }
    return t.prompt || KIND_LABEL[t.kind] || t.kind;
  }

  paint(): void {
    const m = this.hub.st.mix;
    const layers = m?.layers ?? [];
    patchList(this.rows, layers.map((l, i) => ({ l, i })), {
      key: (x) => this.layerKey(x.l, x.i),
      create: (x) => {
        const n = el(`<div class="fs-table-row fs-audio-mix-row"><span class="fs-cell"><span class="fs-badge"></span></span><span class="fs-cell fs-audio-mix-name"></span>
<span class="fs-cell">${num('Start', 's', '0.1', 'start')}</span><span class="fs-cell">${num('Gain', 'dB', '0.5', 'gain')}</span><span class="fs-cell">${num('Fade in', 's', '0.1', 'fin')}</span><span class="fs-cell">${num('Fade out', 's', '0.1', 'fout')}</span>
<span class="fs-cell"><input class="fs-switch" type="checkbox" data-k="duck" aria-label="Duck under the voice"></span><span class="fs-cell"><input class="fs-switch" type="checkbox" data-k="loop" aria-label="Loop to the end of the clip"></span>
<span class="fs-cell"><button class="fs-icon-btn is-sm" type="button" data-act="remove" aria-label="Take out of the mix" title="Take out of the mix">${icon('close', 14)}</button></span></div>`);
        this.paintRow(n, x.l);
        return n;
      },
      update: (n, x) => this.paintRow(n, x.l),
    });
    setHidden(q(this.root, '.fs-empty'), layers.length > 0 || !m);
    if (m) {
      for (const k of ['duck_db', 'target_lufs', 'peak_db'] as const) setValue(q<HTMLInputElement>(this.root, `.fs-audio-mix-foot [data-k="${k}"]`), String(m[k]));
      if (!this.saving && this.state.textContent !== 'Not saved') setText(this.state, m.id ? `Saved · version ${m.rev}` : 'Made from the chosen takes. Not saved yet: the first change saves it.');
    } else setText(this.state, this.hub.st.post ? 'Reading the mix...' : 'This script has no post, so it has no mix.');
    const inMix = new Set(layers.map((l) => l.take_id));
    const st = this.hub.st;
    const pool = [...st.takes.filter((t) => t.status === 'chosen' || (!!t.beat_id && st.script?.beats.some((b) => b.take_id === t.id))), ...st.postTakes.filter((t) => t.status === 'chosen' || t.status === 'ready')]
      .filter((t) => !inMix.has(t.id) && !!t.asset_id);
    const want = pool.map((t) => t.id).join(',');
    if (this.addSel.dataset.ids !== want) {
      this.addSel.dataset.ids = want;
      const opts = pool.map((t) => { const o = document.createElement('option'); o.value = t.id; o.textContent = `${KIND_LABEL[t.kind] ?? t.kind} · ${this.takeName(t)} · ${secs(t.duration_ms)}`; return o; });
      if (!opts.length) { const o = document.createElement('option'); o.value = ''; o.textContent = 'Every chosen take is in the mix'; opts.push(o); }
      this.addSel.replaceChildren(...opts);
    }
    setDisabled(q<HTMLButtonElement>(this.root, '[data-act="add"]'), !m || pool.length === 0);
  }

  private paintRow(n: HTMLElement, l: MixLayer): void {
    const t = this.hub.takeById(l.take_id);
    const badge = q(n, '.fs-badge');
    setText(badge, KIND_LABEL[l.kind] ?? l.kind);
    const name = this.takeName(t);
    setText(q(n, '.fs-audio-mix-name'), name);
    q(n, '.fs-audio-mix-name').title = name;
    setValue(q<HTMLInputElement>(n, '[data-k="start"]'), (l.start_ms / 1000).toFixed(1));
    setValue(q<HTMLInputElement>(n, '[data-k="gain"]'), String(l.gain_db));
    setValue(q<HTMLInputElement>(n, '[data-k="fin"]'), (l.fade_in_ms / 1000).toFixed(1));
    setValue(q<HTMLInputElement>(n, '[data-k="fout"]'), (l.fade_out_ms / 1000).toFixed(1));
    setChecked(q<HTMLInputElement>(n, '[data-k="duck"]'), l.duck);
    setChecked(q<HTMLInputElement>(n, '[data-k="loop"]'), l.loop);
  }

  setMix(m: Mix | null): void { this.hub.st.mix = m; this.paint(); }
}
