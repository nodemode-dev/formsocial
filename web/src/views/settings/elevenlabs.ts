import { api } from '../../api/client';
import { ROUTES, type Model, type Voice } from '../../api/types';
import type { PrefsSection, ViewContext } from '../../ui/frame/api';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { el, setClass, setDisabled, setHidden, setStyleVar, setText, setValue } from '../../ui/kit/dom';
import { openDictionary } from '../audio/dictionary';
import type { SpeechStatus } from '../audio/data';
import { errText, grp, note, ownerOnly, row, say, settingsApi, value } from './rows';

const SECRET = 'elevenlabs.api_key';
export const KEY_EVENT = 'formsocial:elevenlabs-key';
const MODEL_KEYS: Array<{ key: string; label: string; def: string }> = [
  { key: 'elevenlabs.model.speech', label: 'Speech model', def: 'eleven_multilingual_v2' },
  { key: 'elevenlabs.model.sfx', label: 'Sound effects model', def: 'eleven_text_to_sound_v3' },
  { key: 'elevenlabs.model.music', label: 'Music model', def: 'music_v2_5' },
];

export function elevenLabsSection(ctx: ViewContext): PrefsSection {
  const owner = ctx.user.role === 'owner';
  let mounted: HTMLElement | null = null;
  let refresh: () => void = () => undefined;

  const mount = (root: HTMLElement): void => {
    mounted = root;
    const keyGrp = grp('API key');
    const keyState = value('Reading...', false);
    const input = el<HTMLInputElement>('<input class="fs-input is-mono" type="password" autocomplete="off" spellcheck="false" placeholder="Paste the key from elevenlabs.io" aria-label="ElevenLabs API key">');
    const saveBtn = el<HTMLButtonElement>('<button class="fs-btn" type="button">Save</button>');
    const paste = el('<div class="fs-set-inline"></div>');
    paste.append(input, saveBtn);
    const removeBtn = el<HTMLButtonElement>('<button class="fs-btn fs-btn-danger fs-btn-sm" type="button">Remove key</button>');
    const keyMsg = note('');
    keyGrp.append(row('Key', keyState), row('New key', paste), row('Remove the saved key', removeBtn, 'fs-prefs-run'), keyMsg,
      note(owner ? 'The key is kept sealed on the server. FormSocial never shows it again, not even to you.' : `${ownerOnly} The key is kept sealed on the server.`));
    if (!owner) { setDisabled(input, true); setDisabled(saveBtn, true); setDisabled(removeBtn, true); }

    const acct = grp('Your ElevenLabs account');
    const plan = value('Reading...', false);
    const credits = value('', true);
    const meter = el('<div class="fs-meter" role="presentation"><span></span></div>');
    const creditBox = el('<div class="fs-set-credits"></div>');
    creditBox.append(credits, meter);
    const resets = value('', false);
    const parallel = value('', false);
    const music = value('', false);
    const acctErr = note('', 'is-error');
    const refreshBtn = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Check again</button>');
    acct.append(row('Plan', plan), row('Credits', creditBox), row('Credits reset', resets), row('At the same time', parallel), row('Music', music), acctErr, row('Ask ElevenLabs again', refreshBtn, 'fs-prefs-run'));

    const defs = grp('Defaults');
    const voiceSel = el<HTMLSelectElement>('<select aria-label="Default voice"></select>');
    const voiceBox = el('<div class="fs-set-grow"></div>');
    voiceBox.append(voiceSel);
    defs.append(row('Default voice', voiceBox));
    enhanceSelect(voiceSel, { search: 'Find a voice' });
    const modelInputs = new Map<string, HTMLInputElement>();
    for (const m of MODEL_KEYS) {
      const i = el<HTMLInputElement>(`<input class="fs-input is-mono" type="text" spellcheck="false" list="fs-set-models" placeholder="${m.def}" aria-label="${m.label}">`);
      modelInputs.set(m.key, i);
      defs.append(row(m.label, i));
    }
    const dl = el('<datalist id="fs-set-models"></datalist>');
    const defsMsg = note('');
    defs.append(dl, note('Leave a model empty to use the one FormSocial comes with. A script can still pick its own voice and model.'), defsMsg);
    if (!owner) { setDisabled(voiceSel, true); for (const i of modelInputs.values()) setDisabled(i, true); }

    const lib = grp('Voices and pronunciation');
    const voicesBtn = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Refresh voices</button>');
    const voiceCount = note('');
    const dictBtn = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Open...</button>');
    lib.append(row('Read your voice library from ElevenLabs again', voicesBtn, 'fs-prefs-run'), voiceCount, row('Brand pronunciation rules', dictBtn, 'fs-prefs-run'));
    root.append(keyGrp, acct, defs, lib);

    let envKey = false;
    let secretSet = false;
    let secretEnd = '';
    const paintKey = (): void => {
      setText(keyState, secretSet ? `Key kept${secretEnd ? `, ends ${secretEnd}` : ''}` : envKey ? 'Set by ELEVENLABS_API_KEY when the server started' : 'Not set');
      setDisabled(removeBtn, !owner || !secretSet);
    };

    const loadStatus = async (): Promise<void> => {
      setText(plan, 'Reading...');
      try {
        const s = await api.get<SpeechStatus>(`${ROUTES.speech}/status`);
        const sub = s.subscription;
        say(acctErr, s.error ? s.error : '', !!s.error);
        setHidden(acctErr, !s.error);
        if (!sub) {
          setText(plan, s.configured ? 'Not known' : 'No key yet');
          for (const v of [credits, resets, parallel, music]) setText(v, '');
          setStyleVar(meter, '--fs-meter', '0%');
          return;
        }
        setText(plan, `${sub.tier || 'Unknown'}${sub.status ? ` (${sub.status})` : ''}`);
        setText(credits, `${sub.credits_used.toLocaleString()} used, ${sub.credits_left.toLocaleString()} of ${sub.credits_limit.toLocaleString()} left`);
        const share = sub.credits_limit ? sub.credits_left / sub.credits_limit : 0;
        setStyleVar(meter, '--fs-meter', `${Math.round(share * 100)}%`);
        setClass(meter, 'is-warn', share < 0.2 && share >= 0.05);
        setClass(meter, 'is-bad', share < 0.05);
        setText(resets, sub.resets_at ? new Date(sub.resets_at).toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' }) : 'Not known');
        setText(parallel, `${sub.speech_parallel} voice, ${sub.sfx_parallel} sound effect, ${sub.music_parallel} music`);
        setText(music, sub.music_allowed ? 'Your plan includes music' : 'Your plan does not include music');
      } catch (e) { setText(plan, 'Not known'); say(acctErr, errText(e), true); setHidden(acctErr, false); }
    };

    const fillVoices = (voices: Voice[], cur: string): void => {
      const opt = (v: string, t: string): HTMLOptionElement => { const o = document.createElement('option'); o.value = v; o.textContent = t; return o; };
      const nodes: Array<HTMLOptionElement | HTMLOptGroupElement> = [opt('', 'None: each script picks its own')];
      for (const [label, list] of [['Your voices', voices.filter((v) => v.category !== 'premade')], ['Default voices', voices.filter((v) => v.category === 'premade')]] as const) {
        if (!list.length) continue;
        const g = document.createElement('optgroup');
        g.label = label;
        for (const v of list) g.append(opt(v.id, v.name));
        nodes.push(g);
      }
      if (cur && !voices.some((v) => v.id === cur)) nodes.push(opt(cur, cur));
      voiceSel.replaceChildren(...nodes);
      voiceSel.value = cur;
      setText(voiceCount, `${voices.length} ${voices.length === 1 ? 'voice' : 'voices'} known: ${voices.filter((v) => v.category !== 'premade').length} of yours, ${voices.filter((v) => v.category === 'premade').length} from ElevenLabs.`);
    };

    let values: Record<string, string> = {};
    const loadAll = async (): Promise<void> => {
      const [st, env, voices, models] = await Promise.allSettled([settingsApi.read(), settingsApi.env(), api.get<{ voices: Voice[] }>(`${ROUTES.speech}/voices`), api.get<{ models: Model[] }>(`${ROUTES.speech}/models`)]);
      if (st.status === 'fulfilled') { values = st.value.values; secretSet = !!st.value.secrets[SECRET]; secretEnd = st.value.secrets_last4?.[SECRET] ?? ''; }
      if (env.status === 'fulfilled') envKey = !!env.value.find((i) => i.name === 'ELEVENLABS_API_KEY')?.set;
      paintKey();
      for (const m of MODEL_KEYS) setValue(modelInputs.get(m.key) as HTMLInputElement, values[m.key] ?? '');
      fillVoices(voices.status === 'fulfilled' ? voices.value.voices : [], values['voice.default_id'] ?? '');
      if (models.status === 'fulfilled') dl.replaceChildren(...models.value.models.map((m) => { const o = document.createElement('option'); o.value = m.id; o.label = m.name; return o; }));
      void loadStatus();
    };
    refresh = () => void loadAll();

    const saveValue = async (k: string, v: string): Promise<void> => {
      say(defsMsg, 'Saving...');
      try { const out = await settingsApi.write({ [k]: v }); values = out.values; say(defsMsg, 'Saved.'); } catch (e) { say(defsMsg, errText(e), true); }
    };
    voiceSel.addEventListener('change', () => void saveValue('voice.default_id', voiceSel.value));
    for (const [k, i] of modelInputs) i.addEventListener('change', () => void saveValue(k, i.value.trim()));

    const saveKey = async (): Promise<void> => {
      const v = input.value.trim();
      if (!v) { say(keyMsg, 'Paste the key first.', true); input.focus(); return; }
      setDisabled(saveBtn, true);
      say(keyMsg, 'Saving...');
      try {
        await api.put(`${ROUTES.settings}/secrets/${SECRET}`, { value: v });
        input.value = '';
        secretSet = true;
        secretEnd = v.length >= 8 ? v.slice(-4) : '';
        paintKey();
        say(keyMsg, 'Key saved. Checking it with ElevenLabs...');
        await loadStatus();
        say(keyMsg, 'Key saved.');
        ctx.toast('ElevenLabs key saved.');
        document.dispatchEvent(new Event(KEY_EVENT));
      } catch (e) { say(keyMsg, errText(e), true); } finally { setDisabled(saveBtn, !owner); }
    };
    saveBtn.addEventListener('click', () => void saveKey());
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); void saveKey(); } });
    removeBtn.addEventListener('click', () => {
      void ctx.confirm('Remove the ElevenLabs key?', 'FormSocial stops making voice, sound and music until a key is added again. Takes you already made are kept.', 'Remove key', true).then(async (ok) => {
        if (!ok) return;
        try {
          await api.del(`${ROUTES.settings}/secrets/${SECRET}`);
          secretSet = false;
          paintKey();
          say(keyMsg, envKey ? 'Saved key removed. The key from ELEVENLABS_API_KEY is still used until the server restarts without it.' : 'Key removed.');
          await loadStatus();
          document.dispatchEvent(new Event(KEY_EVENT));
        } catch (e) { say(keyMsg, errText(e), true); }
      });
    });
    refreshBtn.addEventListener('click', () => void loadStatus());
    voicesBtn.addEventListener('click', () => {
      setDisabled(voicesBtn, true);
      say(voiceCount, 'Reading your voices from ElevenLabs...');
      api.get<{ voices: Voice[] }>(`${ROUTES.speech}/voices?refresh=1`).then((o) => fillVoices(o.voices, values['voice.default_id'] ?? '')).catch((e) => say(voiceCount, errText(e), true)).finally(() => setDisabled(voicesBtn, false));
    });
    dictBtn.addEventListener('click', () => openDictionary((t, k) => ctx.toast(t, k)));
    void loadAll();
  };

  return { id: 'elevenlabs', title: 'ElevenLabs', icon: 'waveform', order: 30, mount, show: () => { if (mounted) refresh(); } };
}
