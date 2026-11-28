import { api } from '../../api/client';
import { ROUTES, type Job, type Take, type TakeKind } from '../../api/types';
import { el, patchList, q, setClass, setDisabled, setHidden, setStyleVar, setText } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { ago, errText, secs } from './data';
import { paintTakeRow, takeRow, wireTakeRows } from './takespop';
import type { Hub } from './state';

interface Spec { kind: Exclude<TakeKind, 'voice'>; title: string; ic: 'spark' | 'music'; min: number; max: number; unit: string; hint: string }

const SPECS: Spec[] = [
  { kind: 'sfx', title: 'Sound effects', ic: 'spark', min: 0.5, max: 30, unit: 's', hint: 'Leave the length empty and ElevenLabs picks it. 0.5 to 30 seconds.' },
  { kind: 'music', title: 'Music', ic: 'music', min: 3, max: 300, unit: 's', hint: '3 seconds to 5 minutes.' },
];

class Panel {
  readonly root: HTMLElement;
  private readonly prompt: HTMLTextAreaElement;
  private readonly len: HTMLInputElement;
  private readonly gen: HTMLButtonElement;
  private readonly list: HTMLElement;
  private readonly jobLine: HTMLElement;
  private readonly msg: HTMLElement;
  private readonly extra: HTMLInputElement;
  private readonly slider: HTMLInputElement | null;

  constructor(private readonly hub: Hub, private readonly spec: Spec) {
    const sfx = spec.kind === 'sfx';
    this.root = el(`<section class="fs-panel fs-audio-snd" data-kind="${spec.kind}">
  <div class="fs-panel-head"><span class="fs-panel-title">${icon(spec.ic, 14)}${spec.title}</span><span class="fs-panel-count"></span><div class="fs-panel-tools"></div></div>
  <div class="fs-group-body">
    <label class="fs-field is-stack"><span>Describe the ${sfx ? 'sound' : 'music'}</span><textarea class="fs-input" rows="2" maxlength="${sfx ? 450 : 4100}" placeholder="${sfx ? 'A soft whoosh as the logo lands' : 'Calm synth bed, slow pulse, no vocals'}"></textarea></label>
    <div class="fs-audio-snd-opts">
      <label class="fs-field is-stack"><span>Length</span><span class="fs-num"><input type="number" min="${spec.min}" max="${spec.max}" step="${sfx ? 0.5 : 1}" placeholder="${sfx ? 'auto' : '15'}" aria-label="Length in seconds"><span class="fs-unit">s</span></span></label>
      ${sfx
        ? `<label class="fs-field is-stack"><span>Follow the words</span><span class="fs-audio-slide"><input class="fs-slider" type="range" min="0" max="1" step="0.05" value="0.3" aria-label="How closely to follow the words"><span class="fs-mono fs-audio-readout">0.30</span></span></label><label class="fs-check fs-audio-snd-check"><input type="checkbox" data-k="extra">Loops</label>`
        : `<label class="fs-check fs-audio-snd-check"><input type="checkbox" data-k="extra" checked>Instrumental</label>`}
    </div>
    <p class="fs-note">${spec.hint}</p>
    <div class="fs-audio-snd-go"><button class="fs-btn" type="button" data-act="gen">Generate</button><span class="fs-audio-snd-job"><span class="fs-audio-job-text"></span><span class="fs-meter" role="presentation"><span></span></span></span></div>
    <p class="fs-note fs-audio-snd-msg"></p>
    <div class="fs-list fs-audio-snd-list"></div>
    <div class="fs-empty is-compact"><span class="fs-empty-title">No ${sfx ? 'sound effects' : 'music'} yet</span><span class="fs-empty-note">Takes you make show here. Choose one to put it in the mix.</span></div>
  </div>
</section>`);
    this.prompt = q<HTMLTextAreaElement>(this.root, 'textarea');
    this.len = q<HTMLInputElement>(this.root, 'input[type="number"]');
    this.gen = q<HTMLButtonElement>(this.root, '[data-act="gen"]');
    this.list = q(this.root, '.fs-audio-snd-list');
    this.jobLine = q(this.root, '.fs-audio-snd-job');
    this.msg = q(this.root, '.fs-audio-snd-msg');
    this.extra = q<HTMLInputElement>(this.root, '[data-k="extra"]');
    this.slider = this.root.querySelector<HTMLInputElement>('.fs-slider');
    this.slider?.addEventListener('input', () => setText(q(this.root, '.fs-audio-readout'), Number(this.slider?.value ?? 0).toFixed(2)));
    this.gen.addEventListener('click', () => { if (this.hub.keyMissing()) this.hub.openKeySettings(); else void this.generate(); });
    wireTakeRows(this.list, hub);
  }

  focus(): void { this.prompt.focus(); this.root.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); }

  private async generate(): Promise<void> {
    const post = this.hub.st.post;
    if (!post) return;
    const text = this.prompt.value.trim();
    if (!text) { this.say('Write what it should sound like first.', true); this.prompt.focus(); return; }
    const raw = this.len.value.trim();
    const n = raw === '' ? 0 : Number(raw);
    const sfx = this.spec.kind === 'sfx';
    if (raw !== '' && (!Number.isFinite(n) || n < this.spec.min || n > this.spec.max)) {
      this.say(sfx ? 'The length must be 0.5 to 30 seconds, or empty to let ElevenLabs pick.' : 'The length must be 3 seconds to 5 minutes.', true);
      this.len.focus();
      return;
    }
    const body = sfx
      ? { text, duration_seconds: n, prompt_influence: Number(this.slider?.value ?? 0.3), loop: this.extra.checked, output_format: '' }
      : { prompt: text, length_ms: Math.round((n || 15) * 1000), instrumental: this.extra.checked, output_format: '' };
    setDisabled(this.gen, true);
    this.say('', false);
    const go = async (): Promise<void> => {
      try {
        const j = await api.post<Job>(`${ROUTES.voice}/posts/${encodeURIComponent(post.id)}/${sfx ? 'sfx' : 'music'}`, body);
        this.hub.st.jobs.set(j.id, j);
        this.paint();
      } catch (e) {
        this.say(errText(e), true);
        this.hub.rememberFailure(go);
      } finally { this.paint(); }
    };
    await go();
  }

  private say(text: string, bad: boolean): void {
    setText(this.msg, text);
    setClass(this.msg, 'is-error', bad);
  }

  private job(): Job | undefined {
    const post = this.hub.st.post;
    const kind = `voice.${this.spec.kind}`;
    for (const j of this.hub.st.jobs.values()) if (j.kind === kind && (j.status === 'queued' || j.status === 'running') && j.payload.includes(post?.id ?? '-')) return j;
    return undefined;
  }

  paint(): void {
    const st = this.hub.st;
    const sfx = this.spec.kind === 'sfx';
    const takes: Take[] = st.postTakes.filter((t) => t.kind === this.spec.kind).sort((a, b) => b.created_at - a.created_at);
    setText(q(this.root, '.fs-panel-count'), takes.length ? String(takes.length) : '');
    patchList(this.list, takes, {
      key: (t) => t.id,
      create: (t) => { const n = takeRow(); this.paintRow(n, t); return n; },
      update: (n, t) => this.paintRow(n, t),
    });
    setHidden(q(this.root, '.fs-empty'), takes.length > 0);
    const missing = this.hub.keyMissing();
    const sub = st.status?.subscription;
    const blocked = !sfx && !!sub && !sub.music_allowed;
    const j = this.job();
    setClass(this.jobLine, 'is-on', !!j);
    setText(q(this.jobLine, '.fs-audio-job-text'), j ? (j.note || (j.status === 'queued' ? 'Waiting to start' : 'Working')) : '');
    setStyleVar(q(this.jobLine, '.fs-meter'), '--fs-meter', `${Math.round((j?.progress ?? 0) * 100)}%`);
    setText(this.gen, missing ? 'Add your ElevenLabs key' : 'Generate');
    setDisabled(this.gen, !st.post || (!missing && (blocked || !!j)));
    if (missing) this.say('ElevenLabs has no key yet, so nothing can be made. The button opens Settings.', false);
    else if (blocked) this.say('Your ElevenLabs plan does not include music. Music needs a paid plan; change it on elevenlabs.io and refresh.', true);
    else if (!st.post) this.say('This script has no post, so there is nowhere to keep sounds.', false);
    else if (this.msg.textContent && !this.msg.classList.contains('is-error')) this.say('', false);
  }

  private paintRow(n: HTMLElement, t: Take): void {
    const title = t.prompt || (this.spec.kind === 'sfx' ? 'Sound effect' : 'Music');
    paintTakeRow(n, t, title, [secs(t.duration_ms), `${t.cost_credits} credits`, ago(t.created_at)].join(' · '));
  }
}

export class Sounds {
  readonly root: HTMLElement;
  readonly sfx: Panel;
  readonly music: Panel;
  constructor(hub: Hub) {
    this.root = el('<section class="fs-section fs-audio-sounds"><div class="fs-section-head"><h2 class="fs-section-title">Sound effects and music</h2><span class="fs-note">These belong to the post, so every size gets them.</span></div><div class="fs-audio-snd-grid"></div></section>');
    const [a, b] = SPECS;
    this.sfx = new Panel(hub, a as Spec);
    this.music = new Panel(hub, b as Spec);
    q(this.root, '.fs-audio-snd-grid').append(this.sfx.root, this.music.root);
  }
  paint(): void { this.sfx.paint(); this.music.paint(); }
}
