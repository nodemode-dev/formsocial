import type { Voice } from '../../api/types';
import { Dialog } from '../../ui/kit/dialogs';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, q, setChecked, setClass, setDisabled, setHidden, setStyleVar, setText, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { chars, secs, sortedBeats, spokenLine, STATUS_BADGE, STATUS_LABEL } from './data';
import { onPlaying, playIcons, playing, setPlayIcon, toggle } from './player';
import { NO_KEY, type Hub } from './state';

export interface HeaderActions {
  setVoice(id: string): void;
  setModel(id: string): void;
  setFit(on: boolean): void;
  favourite(v: Voice): void;
  dictionary(): void;
}

export class Header {
  readonly root: HTMLElement;
  private readonly voiceSel: HTMLSelectElement;
  private readonly modelSel: HTMLSelectElement;
  private readonly preview: HTMLButtonElement;
  private readonly star: HTMLButtonElement;
  private readonly all: HTMLButtonElement;
  private readonly fit: HTMLInputElement;
  private readonly jobLine: HTMLElement;

  constructor(private readonly hub: Hub, act: HeaderActions) {
    this.root = el(`<div class="fs-audio-head">
  <div class="fs-page-head">
    <div class="fs-audio-head-text"><h1 class="fs-page-title"></h1><p class="fs-page-sub fs-audio-head-sub"><button class="fs-link" type="button" data-act="post"></button><span class="fs-mono" data-k="len"></span><span class="fs-badge" data-k="status"></span></p></div>
    <div class="fs-audio-credits" aria-live="polite"><span class="fs-audio-credits-left fs-mono"></span><div class="fs-meter" role="presentation"><span></span></div><span class="fs-note fs-audio-credits-use"></span></div>
  </div>
  <div class="fs-audio-bar">
    <div class="fs-audio-bar-group"><span class="fs-audio-bar-label">Voice</span><select class="fs-audio-voice" aria-label="Voice"></select><button class="fs-icon-btn" type="button" data-act="preview" aria-label="Hear a sample of this voice">${playIcons(16)}</button><button class="fs-icon-btn" type="button" data-act="star" aria-pressed="false" aria-label="Favourite voice">${icon('star', 16)}</button></div>
    <div class="fs-audio-bar-group"><span class="fs-audio-bar-label">Model</span><select class="fs-audio-model" aria-label="Model"></select></div>
    <label class="fs-audio-bar-group fs-audio-fit" title="When a line is too long for its beat, read it again a little faster, up to 1.2 times"><input class="fs-switch" type="checkbox" aria-label="Fit lines to their windows">Fit lines to their windows</label>
    <span class="fs-audio-bar-gap"></span>
    <button class="fs-btn fs-btn-ghost" type="button" data-act="dict">${icon('caption', 14)}Pronunciation</button>
    <button class="fs-btn" type="button" data-act="all">${icon('mic', 14)}<span data-k="label">Voice the whole script</span></button>
  </div>
  <div class="fs-audio-jobline"><span class="fs-meter" role="presentation"><span></span></span><span class="fs-note fs-audio-jobline-text"></span><button class="fs-btn fs-btn-sm" type="button" data-act="key">Open Settings</button></div>
</div>`);
    this.voiceSel = q<HTMLSelectElement>(this.root, '.fs-audio-voice');
    this.modelSel = q<HTMLSelectElement>(this.root, '.fs-audio-model');
    enhanceSelect(this.voiceSel, { search: 'Find a voice' });
    enhanceSelect(this.modelSel);
    this.preview = q<HTMLButtonElement>(this.root, '[data-act="preview"]');
    this.star = q<HTMLButtonElement>(this.root, '[data-act="star"]');
    this.all = q<HTMLButtonElement>(this.root, '[data-act="all"]');
    this.fit = q<HTMLInputElement>(this.root, '.fs-audio-fit input');
    this.jobLine = q(this.root, '.fs-audio-jobline');
    this.voiceSel.addEventListener('change', () => act.setVoice(this.voiceSel.value));
    this.modelSel.addEventListener('change', () => act.setModel(this.modelSel.value));
    this.fit.addEventListener('change', () => act.setFit(this.fit.checked));
    this.root.addEventListener('click', (e) => {
      const a = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act;
      const v = this.voice();
      if (a === 'post' && hub.st.script?.post_id) hub.ctx.go('posts', hub.st.script.post_id);
      if (a === 'preview' && v?.preview_url) toggle(`preview:${v.id}`, v.preview_url, (m) => hub.ctx.toast(m, 'error'));
      if (a === 'star' && v) act.favourite(v);
      if (a === 'dict') act.dictionary();
      if (a === 'key') hub.openKeySettings();
      if (a === 'all') { if (hub.keyMissing()) hub.openKeySettings(); else void hub.voiceAll(); }
    });
    onPlaying((k) => setPlayIcon(this.preview, !!k && k === `preview:${this.voice()?.id ?? ''}`));
  }

  focusVoice(): void { q<HTMLButtonElement>(this.root, '.fs-audio-voice + .fs-dd-btn').click(); }

  private voice(): Voice | undefined {
    const id = this.voiceSel.value;
    return this.hub.st.voices.find((v) => v.id === id);
  }

  paintVoices(): void {
    const st = this.hub.st;
    const key = st.voices.map((v) => `${v.id}:${v.favourite ? 1 : 0}:${v.name}`).join('|') + `#${st.script?.voice_id ?? ''}`;
    if (this.voiceSel.dataset.list !== key) {
      this.voiceSel.dataset.list = key;
      const opt = (v: string, label: string): HTMLOptionElement => { const o = document.createElement('option'); o.value = v; o.textContent = label; return o; };
      const group = (label: string, list: Voice[]): HTMLOptGroupElement | null => {
        if (!list.length) return null;
        const g = document.createElement('optgroup');
        g.label = label;
        for (const v of list) g.append(opt(v.id, v.favourite ? `${v.name} (favourite)` : v.name));
        return g;
      };
      const own = st.voices.filter((v) => v.category !== 'premade');
      const defs = st.voices.filter((v) => v.category === 'premade');
      const fav = (a: Voice, b: Voice): number => Number(b.favourite) - Number(a.favourite);
      const nodes: Array<HTMLOptionElement | HTMLOptGroupElement> = [opt('', 'Default voice')];
      for (const g of [group('Your voices', [...own].sort(fav)), group('Default voices', [...defs].sort(fav))]) if (g) nodes.push(g);
      const cur = st.script?.voice_id ?? '';
      if (cur && !st.voices.some((v) => v.id === cur)) nodes.push(opt(cur, `A voice not in your library (${cur})`));
      this.voiceSel.replaceChildren(...nodes);
    }
    const id = st.script?.voice_id ?? '';
    if (this.voiceSel.value !== id) this.voiceSel.value = id;
    const v = this.voice();
    setDisabled(this.preview, !v?.preview_url);
    setDisabled(this.star, !v);
    this.star.setAttribute('aria-pressed', String(!!v?.favourite));
    setClass(this.star, 'is-active', !!v?.favourite);
    setTitle(this.star, v ? (v.favourite ? 'Take this voice out of your favourites' : 'Keep this voice at the top of the list') : 'Pick a voice first');
    setTitle(this.preview, v?.preview_url ? `Hear ${v.name}` : 'No sample for this voice');
    setPlayIcon(this.preview, !!v && playing() === `preview:${v.id}`);
  }

  paintModels(): void {
    const st = this.hub.st;
    const models = st.models.filter((m) => m.can_speak);
    const cur = st.script?.model_id ?? '';
    const key = models.map((m) => m.id).join('|') + `#${cur}`;
    if (this.modelSel.dataset.list !== key) {
      this.modelSel.dataset.list = key;
      const nodes = [{ id: '', name: 'Default model' }, ...models.map((m) => ({ id: m.id, name: m.can_set_speed ? m.name : `${m.name} (cannot speed up)` }))];
      if (cur && !models.some((m) => m.id === cur)) nodes.push({ id: cur, name: cur });
      this.modelSel.replaceChildren(...nodes.map((m) => { const o = document.createElement('option'); o.value = m.id; o.textContent = m.name; return o; }));
    }
    if (this.modelSel.value !== cur) this.modelSel.value = cur;
    const group = this.modelSel.parentElement;
    let mark = group?.querySelector<HTMLElement>('[data-k="models-note"]') ?? null;
    if (group && !mark) { mark = el('<span class="fs-note" data-k="models-note">built-in list, add a key to see yours</span>'); group.append(mark); }
    const builtIn = st.modelsSource === 'built_in';
    if (mark && mark.style.visibility !== (builtIn ? 'visible' : 'hidden')) mark.style.visibility = builtIn ? 'visible' : 'hidden';
  }

  paint(job: { progress: number; note: string } | null): void {
    const st = this.hub.st;
    const s = st.script;
    setText(q(this.root, '.fs-page-title'), s ? `${s.number ? s.number + ' · ' : ''}${s.title}` : '');
    const post = q(this.root, '[data-act="post"]');
    setText(post, st.post ? `Post: ${st.post.title || 'Untitled post'}` : s?.post_id ? 'Post' : 'No post linked');
    setDisabled(post as HTMLButtonElement, !s?.post_id);
    setText(q(this.root, '[data-k="len"]'), s ? secs(s.length_ms) : '');
    const badge = q(this.root, '[data-k="status"]');
    if (s) { badge.dataset.st = STATUS_BADGE[s.status]; setText(badge, STATUS_LABEL[s.status]); }
    setChecked(this.fit, st.fit);
    this.paintVoices();
    this.paintModels();
    this.paintCredits();
    const missing = this.hub.keyMissing();
    setText(q(this.all, '[data-k="label"]'), missing ? 'Add your ElevenLabs key' : 'Voice the whole script');
    const lines = s ? sortedBeats(s).filter((b) => spokenLine(b.line)).length : 0;
    setDisabled(this.all, !s || (!missing && (lines === 0 || !!job)));
    setTitle(this.all, lines ? `Make a take of each of the ${lines} lines` : 'This script has no lines to voice');
    setClass(this.jobLine, 'is-on', !!job || missing);
    setStyleVar(q(this.jobLine, '.fs-meter'), '--fs-meter', `${Math.round((job?.progress ?? 0) * 100)}%`);
    setHidden(q(this.jobLine, '.fs-meter'), !job);
    setText(q(this.jobLine, '.fs-audio-jobline-text'), job ? job.note || 'Starting...' : missing ? NO_KEY : '');
    setHidden(q(this.jobLine, '[data-act="key"]'), !missing || !!job);
  }

  paintCredits(): void {
    const st = this.hub.st;
    const sub = st.status?.subscription ?? null;
    const left = q(this.root, '.fs-audio-credits-left');
    const meter = q(this.root, '.fs-audio-credits .fs-meter');
    if (sub) {
      setText(left, `${sub.credits_left.toLocaleString()} of ${sub.credits_limit.toLocaleString()} credits left`);
      const share = sub.credits_limit ? sub.credits_left / sub.credits_limit : 0;
      setStyleVar(meter, '--fs-meter', `${Math.round(share * 100)}%`);
      setClass(meter, 'is-warn', share < 0.2 && share >= 0.05);
      setClass(meter, 'is-bad', share < 0.05);
    } else {
      setText(left, st.status ? (st.status.configured ? 'Credits not known' : 'ElevenLabs is not set up') : 'Reading credits...');
      setStyleVar(meter, '--fs-meter', '0%');
    }
    setTitle(left, st.status?.error ?? '');
    const u = st.usage;
    setText(q(this.root, '.fs-audio-credits-use'), u ? `Used here: ${u.today.toLocaleString()} today, ${u.month.toLocaleString()} this month` : '');
  }

  estimate(): { chars: number; lines: number } {
    const s = this.hub.st.script;
    const lines = s ? sortedBeats(s).filter((b) => spokenLine(b.line)) : [];
    return { chars: lines.reduce((n, b) => n + chars(b.line), 0), lines: lines.length };
  }
}

export interface ReadEstimate { characters: number; beats: number; credits_left: number; credits_known?: boolean; voice_id: string; voice_name: string; model_id: string; can_run: boolean; problems: string[] }

export class VoiceAllDialog extends Dialog {
  private readonly facts = el('<dl class="fs-kv"></dl>');
  private readonly problems = el('<div></div>');
  private readonly fix = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm" type="button"></button>');
  private readonly replace = el<HTMLInputElement>('<input type="checkbox">');
  private readonly extra = el('<p class="fs-note"></p>');
  private readonly ok: HTMLButtonElement;
  private resolve: ((v: { replace: boolean } | null) => void) | null = null;
  private fixRun: () => void = () => undefined;
  private static one: VoiceAllDialog | null = null;
  static shared(): VoiceAllDialog { VoiceAllDialog.one ??= new VoiceAllDialog(); return VoiceAllDialog.one; }

  constructor() {
    super('Voice the whole script?', 480);
    const check = el('<label class="fs-check"></label>');
    check.append(this.replace, document.createTextNode('Replace the chosen takes'));
    this.body.append(this.facts, this.problems, this.fix, check, this.extra);
    this.fix.addEventListener('click', () => { const run = this.fixRun; this.finish(null); run(); });
    this.button('Cancel', 'ghost', () => this.finish(null));
    this.ok = this.button('Voice it', 'primary', () => this.finish({ replace: this.replace.checked }));
    this.onClose = () => this.finish(null);
  }

  ask(est: ReadEstimate, hasChosen: boolean, extra: string, fixes: { voice: () => void; key: () => void }): Promise<{ replace: boolean } | null> {
    const rows: Array<[string, string]> = [
      ['Lines', est.beats.toLocaleString()],
      ['Characters', `${est.characters.toLocaleString()}, about ${est.characters.toLocaleString()} credits`],
      ['Credits left', est.credits_known ? est.credits_left.toLocaleString() : 'Not known'],
      ['Voice', est.voice_name || est.voice_id || 'None picked'],
      ['Model', est.model_id || 'Default model'],
    ];
    this.facts.replaceChildren(...rows.flatMap(([k, v]) => { const dt = document.createElement('dt'); dt.textContent = k; const dd = document.createElement('dd'); dd.textContent = v; return [dt, dd]; }));
    this.problems.replaceChildren(...est.problems.map((p) => { const n = el('<p class="fs-note is-error"></p>'); n.textContent = p; return n; }));
    const needVoice = !est.voice_id && est.problems.length > 0;
    const needKey = !needVoice && est.problems.some((p) => /\bkey\b/i.test(p));
    this.fixRun = needVoice ? fixes.voice : needKey ? fixes.key : () => undefined;
    setText(this.fix, needVoice ? 'Pick a voice' : needKey ? 'Open Settings' : '');
    setHidden(this.fix, !needVoice && !needKey);
    this.replace.checked = hasChosen;
    setText(this.extra, extra);
    setHidden(this.extra, !extra);
    setDisabled(this.ok, !est.can_run);
    this.open(est.can_run ? this.ok : needVoice || needKey ? this.fix : null);
    return new Promise((r) => { this.resolve = r; });
  }

  private finish(v: { replace: boolean } | null): void {
    const r = this.resolve;
    this.resolve = null;
    if (this.isOpen) this.close();
    r?.(v);
  }
}
