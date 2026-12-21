import { providersApi, providersChanged, PROVIDERS_EVENT, type ProviderEntry, type ProvidersState } from '../../api/providers';
import type { ViewContext } from '../../ui/frame/api';
import { el, setChecked, setDisabled, setHidden, setText, setValue } from '../../ui/kit/dom';
import { enhanceSelect } from '../../ui/kit/dropdown';
import { errText, grp, note, ownerOnly, row, say } from './rows';

const LOCAL = new Set(['ollama', 'lmstudio']);

export function assistantGroup(ctx: ViewContext): HTMLElement {
  const owner = ctx.user.role === 'owner';
  const g = grp('Assistant and providers');
  const on = el<HTMLInputElement>('<input class="fs-switch" type="checkbox" aria-label="Let the assistant answer in the chat">');
  const sel = el<HTMLSelectElement>('<select aria-label="Provider"></select>');
  const selBox = el('<div class="fs-set-grow"></div>');
  selBox.append(sel);
  const base = el<HTMLInputElement>('<input class="fs-input is-mono" type="url" spellcheck="false" autocomplete="off" aria-label="Address">');
  const model = el<HTMLInputElement>('<input class="fs-input is-mono" type="text" spellcheck="false" list="fs-set-provider-models" aria-label="Model">');
  const models = el('<datalist id="fs-set-provider-models"></datalist>');
  const list = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Show models</button>');
  const key = el<HTMLInputElement>('<input class="fs-input is-mono" type="password" autocomplete="off" spellcheck="false" aria-label="Key">');
  const keySave = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm" type="button">Save key</button>');
  const keyDrop = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Remove key</button>');
  const keyBox = el('<div class="fs-set-inline"></div>');
  keyBox.append(key, keySave, keyDrop);
  const add = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Add your own provider...</button>');
  const keyState = note('');
  const where = note('');
  const msg = note('');
  const baseRow = row('Address', base);
  g.append(
    note('The assistant answers in the chat of the agent panel through a language model provider you choose, and works through FormSocial\'s own tools. It is off until you turn it on. On Android it is how the chat works.'),
    row('Let the assistant answer in the chat', on, 'fs-prefs-check'),
    row('Provider', selBox), baseRow, row('Model', model), models, row('Models the provider offers', list, 'fs-prefs-run'),
    row('Key', keyBox), keyState, where, row('A provider that speaks the OpenAI API', add, 'fs-prefs-run'), msg,
  );
  enhanceSelect(sel, {});

  let state: ProvidersState | null = null;
  let picked = '';
  const entry = (): ProviderEntry | undefined => state?.providers.list.find((x) => x.id === picked);
  const editable = (e: ProviderEntry | undefined): boolean => !!e && (e.kind === 'custom' || LOCAL.has(e.id));

  const paint = (): void => {
    const s = state;
    if (!s) return;
    if (!picked || !s.providers.list.some((x) => x.id === picked)) picked = s.providers.active || s.providers.list[0]?.id || '';
    const ids = s.providers.list.map((x) => x.id).join('|');
    if (sel.dataset.ids !== ids) {
      sel.dataset.ids = ids;
      sel.replaceChildren(...s.providers.list.map((x) => { const o = document.createElement('option'); o.value = x.id; o.textContent = x.name; return o; }));
    }
    if (sel.value !== picked) sel.value = picked;
    setChecked(on, s.assistant.enabled);
    const e = entry();
    setValue(base, e?.base_url ?? '');
    base.readOnly = !editable(e);
    setValue(model, e?.model ?? '');
    const has = !!e && s.has_key[e.id] === true;
    const end = e ? s.key_last4?.[e.id] ?? '' : '';
    setText(keyState, !e ? '' : has ? `A key for ${e.name} is saved${end ? `, ends ${end}` : ''}. FormSocial never shows it and sends it only to ${e.base_url}.` : LOCAL.has(e.id) ? `${e.name} usually needs no key.` : `No key for ${e.name} yet.`);
    setHidden(keyDrop, !has);
    setText(where, s.keys?.backend ? `Keys are kept in: ${s.keys.backend}.` : '');
    if (s.error) say(msg, s.error, true);
    for (const n of [on, sel, base, model, list, key, keySave, keyDrop, add] as Array<HTMLInputElement | HTMLSelectElement | HTMLButtonElement>) setDisabled(n, !owner);
  };
  const take = (s: ProvidersState): void => { state = s; providersChanged(s); paint(); };
  const save = async (change: (p: ProvidersState['providers']) => ProvidersState['providers'], enabled?: boolean): Promise<void> => {
    const s = state;
    if (!s) return;
    say(msg, 'Saving...');
    try {
      take(await providersApi.save(change(s.providers), { enabled: enabled ?? s.assistant.enabled }));
      say(msg, 'Saved. The chat uses it the next time the window opens or reloads.');
    } catch (err) { say(msg, errText(err), true); paint(); }
  };
  const edit = (patch: Partial<ProviderEntry>): Promise<void> => save((p) => ({ ...p, list: p.list.map((x) => (x.id === picked ? { ...x, ...patch } : x)) }));

  on.addEventListener('change', () => void save((p) => ({ ...p, active: p.active || picked }), on.checked));
  sel.addEventListener('change', () => { picked = sel.value; void save((p) => ({ ...p, active: picked })); });
  base.addEventListener('change', () => { if (editable(entry())) void edit({ base_url: base.value.trim() }); });
  model.addEventListener('change', () => void edit({ model: model.value.trim() }));
  list.addEventListener('click', () => {
    const e = entry();
    if (!e) return;
    say(msg, `Asking ${e.name} for its models...`);
    void providersApi.models(e.id).then((out) => {
      models.replaceChildren(...out.models.map((m) => { const o = document.createElement('option'); o.value = m.id; return o; }));
      say(msg, out.models.length ? `${e.name} offers ${out.models.length} models. Pick one in Model.` : `${e.name} lists no models.`);
    }).catch((err: unknown) => say(msg, errText(err), true));
  });
  keySave.addEventListener('click', () => {
    const v = key.value.trim();
    if (!v || !picked) return;
    say(msg, 'Saving the key...');
    void providersApi.setKey(picked, v).then((s) => { key.value = ''; take(s); say(msg, 'The key is saved.'); }).catch((err: unknown) => say(msg, errText(err), true));
  });
  keyDrop.addEventListener('click', () => {
    if (!picked) return;
    void providersApi.setKey(picked, '').then((s) => { take(s); say(msg, 'The key is removed.'); }).catch((err: unknown) => say(msg, errText(err), true));
  });
  add.addEventListener('click', () => {
    void ctx.prompt('Add your own provider', '', { label: 'Name', okLabel: 'Add', note: 'Then fill in its address, such as https://example.com/v1, its model and its key.' }).then((name) => {
      const n = (name ?? '').trim();
      if (!n || !state) return;
      let i = 1;
      while (state.providers.list.some((x) => x.id === `custom-${i}`)) i++;
      picked = `custom-${i}`;
      void save((p) => ({ ...p, list: [...p.list, { id: picked, kind: 'custom', name: n, base_url: 'https://example.com/v1', model: '', key_ref: '' }] }));
    });
  });
  document.addEventListener(PROVIDERS_EVENT, (ev) => { const s = (ev as CustomEvent<ProvidersState>).detail; if (s !== state) { state = s; paint(); } });
  if (!owner) say(msg, ownerOnly);
  void providersApi.get().then((s) => { state = s; paint(); }).catch((err: unknown) => say(msg, errText(err), true));
  return g;
}
