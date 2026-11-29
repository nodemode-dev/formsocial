import { api } from '../../api/client';
import { ROUTES, type Job, type Render, type Script, type Take, type Voice } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { el, q, setHidden } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { type BeatJob, BeatsTable } from './beats';
import { errCode, errText, load, parseJson, sortedBeats, spokenLine } from './data';
import { openDictionary } from './dictionary';
import { Header, type ReadEstimate, VoiceAllDialog } from './header';
import { ScriptList } from './list';
import { Mixer } from './mixer';
import { stopAll } from './player';
import { Renders } from './renders';
import { Sounds } from './sounds';
import { KEY_EVENT } from '../settings/elevenlabs';
import { newState, type Hub } from './state';
import { TakesPop } from './takespop';
import { Timeline } from './timeline';

const FIT_KEY = 'formsocial.audio.fit';
interface Attempt { speed?: number }
interface BeatResult { beat_id?: string; take?: Take; attempts?: Attempt[]; note?: string; failed?: boolean }
interface ScriptResult { beats?: BeatResult[]; made?: number; failed?: Array<{ position: number; note: string }>; note?: string }

export class Workspace implements Hub {
  readonly st = newState();
  readonly root: HTMLElement;
  readonly list: ScriptList;
  readonly header: Header;
  readonly beats: BeatsTable;
  readonly timeline: Timeline;
  readonly sounds: Sounds;
  readonly mixer: Mixer;
  readonly renders: Renders;
  private readonly pop: TakesPop;
  private readonly main: HTMLElement;
  private readonly page: HTMLElement;
  private readonly none: HTMLElement;
  private token = 0;
  private retry: (() => Promise<void>) | null = null;
  private timers = new Map<string, number>();
  private scriptsLoaded: Promise<void> | null = null;

  constructor(readonly ctx: ViewContext) {
    try { this.st.fit = localStorage.getItem(FIT_KEY) !== 'off'; } catch { this.st.fit = true; }
    this.list = new ScriptList(this.st, (id) => ctx.go('audio', id));
    this.header = new Header(this, {
      setVoice: (id) => void this.saveScriptField({ voice_id: id }),
      setModel: (id) => void this.saveScriptField({ model_id: id }),
      setFit: (on) => { this.st.fit = on; try { localStorage.setItem(FIT_KEY, on ? 'on' : 'off'); } catch { return; } },
      favourite: (v) => void this.favourite(v),
      dictionary: () => openDictionary((t, k) => ctx.toast(t, k)),
    });
    this.beats = new BeatsTable(this);
    this.timeline = new Timeline(this);
    this.sounds = new Sounds(this);
    this.mixer = new Mixer(this);
    this.renders = new Renders(this);
    this.pop = new TakesPop(this);
    this.root = el('<div class="fs-audio"><div class="fs-audio-main"><div class="fs-page fs-audio-page" hidden></div></div></div>');
    this.root.prepend(this.list.root);
    this.main = q(this.root, '.fs-audio-main');
    this.page = q(this.root, '.fs-audio-page');
    this.page.append(this.header.root, this.beats.root, this.timeline.root, this.sounds.root, this.mixer.root, this.renders.root);
    this.none = el(`<div class="fs-empty fs-audio-none"><span class="fs-empty-icon">${icon('audio', 18)}</span><span class="fs-empty-title">Pick a script</span><span class="fs-empty-note">Choose a script on the left to voice its beats, add sound and music, and render every size of its video.</span></div>`);
    this.main.prepend(this.none);
  }

  keyMissing(): boolean { return this.st.status !== null && !this.st.status.configured; }
  takeById(id: string): Take | undefined { return this.st.takes.find((t) => t.id === id) ?? this.st.postTakes.find((t) => t.id === id) ?? this.st.voiceTakes.get(id); }
  openKeySettings(): void { this.ctx.openPrefs('elevenlabs'); }
  rememberFailure(fn: () => Promise<void>): void { this.retry = fn; this.ctx.refreshChrome(); }
  get canRetry(): boolean { return !!this.retry; }
  runRetry(): void { const r = this.retry; this.retry = null; this.ctx.refreshChrome(); if (r) void r(); }

  private later(key: string, fn: () => void, ms = 250): void {
    window.clearTimeout(this.timers.get(key));
    this.timers.set(key, window.setTimeout(fn, ms));
  }

  start(): void {
    void this.loadScripts();
    void this.loadAllTakes();
    void this.loadSpeech();
    void load.tooling().then((t) => { this.st.tooling = t; this.renders.paint(); }).catch(() => undefined);
    void load.jobs().then((js) => { for (const j of js) if (j.status === 'queued' || j.status === 'running') this.st.jobs.set(j.id, j); this.paintJobs(); }).catch(() => undefined);
    this.ctx.on<Job>('job', (j) => this.onJob(j));
    document.addEventListener(KEY_EVENT, () => void this.loadSpeech());
    this.ctx.on<Take>('take', (t) => this.onTake(t));
    this.ctx.on<{ id?: string; post_id?: string; reason?: string }>('post', (p) => this.onPost(p));
    this.ctx.on<Render>('render', (r) => { if (r?.post_id && r.post_id === this.st.post?.id) this.later('renders', () => this.refreshRenders()); });
  }

  reload(): void {
    void this.loadScripts();
    void this.loadAllTakes();
    void this.loadSpeech();
    if (this.st.script) this.openScript(this.st.script.id, true);
  }

  loadScripts(): Promise<void> {
    const p = load.scripts().then((list) => {
      this.st.scripts = list;
      this.list.paint();
      const cur = this.st.script;
      if (cur) {
        const fresh = list.find((s) => s.id === cur.id);
        if (fresh && fresh.rev >= cur.rev) { this.st.script = fresh; this.paintScript(); }
      }
      this.ctx.refreshNav();
    }).catch((e) => { this.ctx.toast(errText(e, 'The scripts could not be read. Reload to try again.'), 'error'); });
    this.scriptsLoaded = p;
    return p;
  }

  async notVoiced(): Promise<number> {
    if (!this.scriptsLoaded) void this.loadScripts();
    await this.scriptsLoaded;
    return this.st.scripts.filter((s) => s.status === 'proposed' || s.status === 'approved').length;
  }

  private async loadAllTakes(): Promise<void> {
    try {
      const takes = await load.takes('kind=voice');
      this.st.voiceTakes = new Map(takes.map((t) => [t.id, t]));
      this.list.paint();
    } catch { return; }
  }

  async loadSpeech(): Promise<void> {
    const [status, usage, voices, models] = await Promise.allSettled([load.status(), load.usage(), load.voices(), load.modelList()]);
    if (status.status === 'fulfilled') this.st.status = status.value;
    if (usage.status === 'fulfilled') this.st.usage = usage.value;
    if (voices.status === 'fulfilled') this.st.voices = voices.value;
    if (models.status === 'fulfilled') { this.st.models = models.value.models; this.st.modelsSource = models.value.source; }
    this.paintAll();
  }

  show(rest: string): void {
    const id = decodeURIComponent(rest.split('/')[0] ?? '');
    if (!id) { this.closeScript(); return; }
    if (this.st.script?.id === id) return;
    this.openScript(id, false);
  }

  hide(): void { stopAll(); this.pop.close(false); }

  private closeScript(): void {
    this.token += 1;
    this.timeline.stop();
    this.st.script = null;
    this.st.post = null;
    setHidden(this.page, true);
    setHidden(this.none, false);
    this.list.setSelected('');
    this.ctx.setTitle('Audio');
    this.ctx.refreshChrome();
  }

  openScript(id: string, keep: boolean): void {
    const token = ++this.token;
    const known = this.st.scripts.find((s) => s.id === id) ?? null;
    if (!keep) {
      this.timeline.stop();
      this.pop.close(false);
      this.st.post = null; this.st.takes = []; this.st.postTakes = []; this.st.mix = null; this.st.renders = []; this.st.selected = '';
      this.main.scrollTop = 0;
    }
    if (known) this.st.script = known;
    setHidden(this.none, true);
    setHidden(this.page, !this.st.script);
    this.list.setSelected(id);
    this.paintAll();
    void load.script(id).then(async (s) => {
      if (token !== this.token) return;
      this.st.script = s;
      setHidden(this.page, false);
      this.ctx.setTitle(`Audio · ${s.title}`);
      this.paintAll();
      await Promise.allSettled([this.refreshTakes(), s.post_id ? this.loadPost(s.post_id, token) : Promise.resolve()]);
    }).catch((e) => {
      if (token !== this.token) return;
      this.ctx.toast(errText(e, 'That script could not be opened.'), 'error');
      if (!this.st.script) this.closeScript();
    });
  }

  private async loadPost(postId: string, token: number): Promise<void> {
    try {
      const post = await load.post(postId);
      if (token !== this.token) return;
      this.st.post = post;
      this.paintAll();
    } catch (e) { this.ctx.toast(errText(e, 'The post of this script could not be read.'), 'error'); }
    this.refreshPostTakes();
    this.refreshMix();
    this.refreshRenders();
  }

  async refreshTakes(): Promise<void> {
    const s = this.st.script;
    if (!s) return;
    try {
      const takes = await load.takes(`script_id=${encodeURIComponent(s.id)}&kind=voice`);
      if (this.st.script?.id !== s.id) return;
      this.st.takes = takes;
      for (const t of takes) this.st.voiceTakes.set(t.id, t);
      this.paintScript();
      this.list.paint();
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  refreshPostTakes(): void {
    const p = this.st.post;
    if (!p) return;
    void load.takes(`post_id=${encodeURIComponent(p.id)}`).then((takes) => {
      if (this.st.post?.id !== p.id) return;
      this.st.postTakes = takes.filter((t) => t.kind !== 'voice');
      this.sounds.paint();
      this.mixer.paint();
    }).catch((e) => this.ctx.toast(errText(e), 'error'));
  }

  refreshMix(): void {
    const p = this.st.post;
    if (!p) return;
    void load.mix(p.id).then((m) => { if (this.st.post?.id === p.id) this.mixer.setMix(m); }).catch((e) => this.ctx.toast(errText(e), 'error'));
  }

  refreshRenders(): void {
    const p = this.st.post;
    if (!p) return;
    void load.renders(p.id).then((r) => { if (this.st.post?.id !== p.id) return; this.st.renders = r; this.renders.paint(); }).catch((e) => this.ctx.toast(errText(e), 'error'));
  }

  private paintScript(): void {
    this.header.paint(this.scriptJob());
    this.beats.setJobs(this.beatJobs());
    this.timeline.paint();
    this.pop.paint();
    this.mixer.paint();
  }

  paintAll(): void {
    this.paintScript();
    this.sounds.paint();
    this.renders.paint();
    this.ctx.refreshChrome();
  }

  private paintJobs(): void {
    this.header.paint(this.scriptJob());
    this.beats.setJobs(this.beatJobs());
    this.sounds.paint();
    this.renders.paint();
  }

  private scriptJob(): { progress: number; note: string } | null {
    const s = this.st.script;
    if (!s) return null;
    for (const j of this.st.jobs.values()) {
      if (j.kind !== 'voice.script' || (j.status !== 'queued' && j.status !== 'running')) continue;
      if (parseJson<{ script_id?: string }>(j.payload)?.script_id === s.id) return { progress: j.progress, note: j.status === 'queued' ? 'Waiting to start.' : j.note };
    }
    return null;
  }

  private beatJobs(): Map<string, BeatJob> {
    const out = new Map<string, BeatJob>();
    const s = this.st.script;
    if (!s) return out;
    const spoken = sortedBeats(s).filter((b) => spokenLine(b.line));
    for (const j of this.st.jobs.values()) {
      if (j.status !== 'queued' && j.status !== 'running') continue;
      const p = parseJson<{ beat_id?: string; script_id?: string }>(j.payload);
      if (j.kind === 'voice.beat' && p?.beat_id && s.beats.some((b) => b.id === p.beat_id)) {
        out.set(p.beat_id, { state: j.status === 'queued' ? 'waiting' : 'reading', progress: j.progress, note: j.status === 'queued' ? 'Waiting' : (j.note || 'Reading') });
      }
      if (j.kind === 'voice.script' && p?.script_id === s.id) {
        const m = /beat (\d+) of/.exec(j.note);
        const at = j.status === 'queued' || !m ? 0 : Number(m[1]) - 1;
        spoken.forEach((b, i) => {
          if (i < at) return;
          out.set(b.id, i === at && j.status === 'running' ? { state: 'reading', progress: 0.5, note: 'Reading' } : { state: 'waiting', progress: 0, note: 'Waiting' });
        });
      }
    }
    return out;
  }

  private onJob(j: Job): void {
    if (!j?.id || !(j.kind.startsWith('voice.') || j.kind.startsWith('render.'))) return;
    const live = j.status === 'queued' || j.status === 'running';
    const had = this.st.jobs.has(j.id);
    if (live) this.st.jobs.set(j.id, j); else this.st.jobs.delete(j.id);
    this.later('jobs', () => this.paintJobs(), 60);
    if (live) return;
    const p = parseJson<{ beat_id?: string; script_id?: string; post_id?: string }>(j.payload);
    if (j.kind === 'voice.beat' || j.kind === 'voice.script') {
      this.readSpeeds(j);
      if (this.st.script && (p?.script_id === this.st.script.id || this.st.script.beats.some((b) => b.id === p?.beat_id))) {
        void this.refreshTakes();
        this.later('script', () => { const s = this.st.script; if (s) void load.script(s.id).then((x) => { if (this.st.script?.id === x.id) { this.st.script = x; this.paintScript(); } }); }, 300);
      }
      this.later('speech', () => void this.loadSpeech(), 800);
      if (j.status === 'failed' && had) {
        this.ctx.toast(j.error || 'The voice job failed.', 'error');
        const beatId = p?.beat_id;
        if (beatId) this.rememberFailure(() => this.generateBeat(beatId));
        else this.rememberFailure(() => this.voiceAll());
      }
      if (j.status === 'done' && j.kind === 'voice.script' && had) {
        const r = parseJson<ScriptResult & { new_takes?: Array<{ position: number; chosen: boolean }> }>(j.result);
        const fresh = [...(r?.new_takes ?? [])].sort((a, b) => a.position - b.position);
        const list = fresh.map((t) => `${t.position + 1}${t.chosen ? '' : ' (not chosen)'}`);
        const which = list.length ? ` New takes: line${list.length > 1 ? 's' : ''} ${list.length > 1 ? `${list.slice(0, -1).join(', ')} and ${list[list.length - 1]}` : list[0]}.` : '';
        if (r?.failed?.length) this.ctx.toast(`${r.note || `${r.failed.length} lines could not be voiced.`}${which}`, 'error');
        else this.ctx.toast(`${r?.note || 'Every line has a take.'}${which}`);
      }
      if (j.status === 'done' && j.kind === 'voice.beat' && had) {
        const r = parseJson<BeatResult>(j.result);
        const take = r?.take;
        if (r?.failed || (r?.note && !take)) this.ctx.toast(r.note || 'That line could not be voiced.', r.failed ? 'error' : 'info');
        else if (take && take.status !== 'chosen') {
          const b = this.st.script?.beats.find((x) => x.id === take.beat_id);
          const over = take.overrun_ms > 0 ? ` It runs ${(take.overrun_ms / 1000).toFixed(1)} s past the beat.` : '';
          this.ctx.toast(`A new take of beat ${b ? b.position + 1 : ''} is ready.${over}`.replace(' beat  is', ' this beat is'), 'info', { label: 'Choose it', run: () => void this.choose(take.id) });
        }
      }
    }
    if ((j.kind === 'voice.sfx' || j.kind === 'voice.music') && p?.post_id === this.st.post?.id) {
      this.refreshPostTakes();
      this.later('speech', () => void this.loadSpeech(), 800);
      if (j.status === 'failed' && had) this.ctx.toast(j.error || 'The sound could not be made.', 'error');
    }
    if (j.kind === 'render.asset') {
      this.later('renders', () => this.refreshRenders());
      if (j.status === 'failed' && had) this.ctx.toast(j.error || 'The render failed.', 'error');
    }
  }

  private readSpeeds(j: Job): void {
    const keep = (r: BeatResult | undefined): void => {
      const last = r?.attempts?.[r.attempts.length - 1];
      if (r?.take?.id && last?.speed) this.st.speeds.set(r.take.id, last.speed);
    };
    if (j.kind === 'voice.beat') keep(parseJson<BeatResult>(j.result) ?? undefined);
    else for (const b of parseJson<ScriptResult>(j.result)?.beats ?? []) keep(b);
  }

  private onTake(t: Take): void {
    if (!t?.id) return;
    if (t.kind === 'voice') this.st.voiceTakes.set(t.id, t);
    if (this.st.script && t.script_id === this.st.script.id) this.later('takes', () => void this.refreshTakes());
    if (this.st.post && t.post_id === this.st.post.id && t.kind !== 'voice') this.later('ptakes', () => this.refreshPostTakes());
    this.later('list', () => this.list.paint());
  }

  private onPost(p: { id?: string; post_id?: string; reason?: string }): void {
    if (!p) return;
    if (p.reason === 'script') this.later('scripts', () => void this.loadScripts(), 400);
    else if (this.st.post && (p.id === this.st.post.id || p.post_id === this.st.post.id)) this.later('post', () => { const id = this.st.post?.id; if (id) void load.post(id).then((x) => { if (this.st.post?.id === x.id) { this.st.post = x; this.paintAll(); } }); });
  }

  private opts(): Record<string, unknown> {
    const s = this.st.script;
    return { voice_id: s?.voice_id ?? '', model_id: s?.model_id ?? '', fit: this.st.fit };
  }

  private failed(e: unknown, retry: () => Promise<void>): void {
    const code = errCode(e);
    if (code === 'no_key') { this.ctx.toast(errText(e), 'error', { label: 'Open Settings', run: () => this.openKeySettings() }); return; }
    if (code === 'no_voice') { this.ctx.toast(errText(e), 'error', { label: 'Pick a voice', run: () => this.header.focusVoice() }); return; }
    this.ctx.toast(errText(e), 'error');
    this.rememberFailure(retry);
  }

  async generateBeat(beatId: string): Promise<void> {
    if (this.keyMissing()) { this.openKeySettings(); return; }
    try {
      const j = await api.post<Job>(`${ROUTES.voice}/beats/${encodeURIComponent(beatId)}/generate`, this.opts());
      this.st.jobs.set(j.id, j);
      this.paintJobs();
    } catch (e) { this.failed(e, () => this.generateBeat(beatId)); }
  }

  async voiceAll(): Promise<void> {
    const s = this.st.script;
    if (!s) return;
    if (this.keyMissing()) { this.openKeySettings(); return; }
    const local = this.header.estimate();
    let est: ReadEstimate;
    let extra = this.st.fit ? 'Lines that run long are read again a little faster, which costs more.' : '';
    try {
      est = await load.estimate(s.id, s.voice_id, s.model_id);
    } catch (e) {
      est = { characters: local.chars, beats: local.lines, credits_left: this.st.status?.subscription?.credits_left ?? 0, credits_known: !!this.st.status?.subscription, voice_id: s.voice_id, voice_name: '', model_id: s.model_id, can_run: local.lines > 0, problems: [] };
      extra = `The estimate could not be read, so these numbers are counted here. ${errText(e)} ${extra}`.trim();
    }
    const hasChosen = s.beats.some((b) => !!b.take_id);
    const answer = await VoiceAllDialog.shared().ask(est, hasChosen, extra, { voice: () => this.header.focusVoice(), key: () => this.openKeySettings() });
    if (!answer) return;
    try {
      const j = await api.post<Job>(`${ROUTES.voice}/scripts/${encodeURIComponent(s.id)}/generate`, { ...this.opts(), replace: answer.replace });
      this.st.jobs.set(j.id, j);
      this.paintJobs();
    } catch (e) { this.failed(e, () => this.voiceAll()); }
  }

  async choose(takeId: string): Promise<void> {
    try {
      const t = await api.post<Take>(`${ROUTES.voice}/takes/${encodeURIComponent(takeId)}/choose`);
      this.patchTake(t);
      if (t.kind === 'voice') {
        const b = this.st.script?.beats.find((x) => x.id === t.beat_id);
        if (b) b.take_id = t.id;
        for (const o of this.st.takes) if (o.beat_id === t.beat_id && o.id !== t.id && o.status === 'chosen') o.status = 'ready';
      } else for (const o of this.st.postTakes) if (o.kind === t.kind && o.id !== t.id && o.status === 'chosen') o.status = 'ready';
      this.paintAll();
      this.sounds.paint();
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  async reject(takeId: string): Promise<void> {
    try {
      const t = await api.post<Take>(`${ROUTES.voice}/takes/${encodeURIComponent(takeId)}/reject`);
      this.patchTake(t);
      const b = this.st.script?.beats.find((x) => x.take_id === t.id);
      if (b) b.take_id = '';
      this.paintAll();
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private patchTake(t: Take): void {
    const swap = (list: Take[]): Take[] => list.map((x) => { if (x.id !== t.id) return x; const n: Take = { ...x, ...t }; const a = t.alignment ?? x.alignment; if (a) n.alignment = a; return n; });
    this.st.takes = swap(this.st.takes);
    this.st.postTakes = swap(this.st.postTakes);
    if (t.kind === 'voice') this.st.voiceTakes.set(t.id, t);
  }

  async saveLine(beatId: string, line: string): Promise<boolean> {
    const s = this.st.script;
    if (!s) return false;
    const beats = sortedBeats(s).map((b) => (b.id === beatId ? { ...b, line } : b));
    try {
      const saved = await load.saveScript(s, beats);
      const had = s.beats.find((b) => b.id === beatId)?.take_id ?? '';
      const lost = !!had && !saved.beats.find((b) => b.id === beatId)?.take_id;
      if (this.st.script?.id === saved.id) { this.st.script = saved; this.paintScript(); }
      if (lost) {
        this.ctx.toast('The line changed, so its chosen take no longer fits. Make a new take for this beat.', 'info');
        void this.refreshTakes();
      }
      void this.loadScripts();
      return true;
    } catch (e) {
      this.ctx.toast(errText(e), 'error');
      if (errCode(e) === 'stale') this.openScript(s.id, true);
      return false;
    }
  }

  private async saveScriptField(patch: Partial<Pick<Script, 'voice_id' | 'model_id' | 'status'>>): Promise<void> {
    const s = this.st.script;
    if (!s) return;
    try {
      const saved = await load.saveScript({ ...s, ...patch });
      if (this.st.script?.id === saved.id) { this.st.script = saved; this.paintScript(); }
      void this.loadScripts();
    } catch (e) {
      this.ctx.toast(errText(e), 'error');
      if (errCode(e) === 'stale') this.openScript(s.id, true); else this.paintScript();
    }
  }

  async setStatus(status: Script['status']): Promise<void> {
    const s = this.st.script;
    if (!s) return;
    try {
      const saved = await load.setStatus(s.id, status);
      if (this.st.script?.id === saved.id) { this.st.script = saved; this.paintScript(); }
      void this.loadScripts();
      this.ctx.toast(status === 'approved' ? 'Script approved.' : 'Script set back to draft.');
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  private async favourite(v: Voice): Promise<void> {
    try {
      const nv = await load.favourite(v.id, !v.favourite);
      this.st.voices = this.st.voices.map((x) => (x.id === nv.id ? nv : x));
      this.header.paintVoices();
    } catch (e) { this.ctx.toast(errText(e), 'error'); }
  }

  select(beatId: string): void {
    if (this.st.selected === beatId) return;
    this.st.selected = beatId;
    this.beats.paint();
    this.timeline.paint();
    this.ctx.refreshChrome();
  }

  openTakes(beatId: string, anchor: HTMLElement, fromKeyboard: boolean): void { this.pop.open(beatId, anchor, fromKeyboard); }

  openSelectedTakes(): void {
    const id = this.st.selected || this.st.script?.beats.find((b) => this.st.takes.some((t) => t.beat_id === b.id))?.id || '';
    const btn = id ? this.beats.rowOf(id)?.querySelector<HTMLElement>('[data-act="takes"]') : null;
    if (id && btn) { this.select(id); this.pop.open(id, btn, true); }
  }

  focusSection(which: 'sfx' | 'music' | 'mix'): void {
    if (which === 'sfx') this.sounds.sfx.focus();
    else if (which === 'music') this.sounds.music.focus();
    else { this.mixer.root.scrollIntoView({ block: 'start', behavior: 'smooth' }); this.mixer.root.querySelector<HTMLElement>('input, button')?.focus({ preventScroll: true }); }
  }
}
