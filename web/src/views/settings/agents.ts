import { api } from '../../api/client';
import { ROUTES } from '../../api/types';
import { TOUR_AGAIN, setDockTourSeen } from '../../dock-tour';
import type { PrefsSection, ViewContext } from '../../ui/frame/api';
import { el, patchList, q, setChecked, setClass, setDisabled, setHidden, setText, setTitle, setValue } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { assistantGroup } from './assistant';
import { errText, grp, note, ownerOnly, row, say, settingsApi } from './rows';

interface Program { title: string; installed: boolean; version: string | null; finding: string; how?: string; install?: string; said?: string; signedIn?: boolean | null }
interface Tool { name: string; title: string; description: string; read_only: boolean }

const PROGRAMS = ['claude', 'codex', 'opencode', 'grok', 'cursor', 'antigravity', 'ollama'] as const;
const CHOICES: Array<{ v: string; label: string; text: string }> = [
  { v: 'ask', label: 'Ask', text: 'Outside agents can read. Before they can change anything, a person has to pick Allowed here. The agent tells you so when it tries.' },
  { v: 'allowed', label: 'Allowed', text: 'Outside agents with a token can read and change posts, scripts, audio and renders, as the person who made the token.' },
  { v: 'blocked', label: 'Blocked', text: 'Outside agents can only read. The agent panel inside FormSocial still works.' },
];

export function agentsSection(ctx: ViewContext): PrefsSection {
  const owner = ctx.user.role === 'owner';
  let reload: () => void = () => undefined;

  const mount = (root: HTMLElement): void => {
    const progGrp = grp('Agent programs on this computer');
    const plist = el('<div class="fs-list"></div>');
    const pmsg = note('Looking for agent programs...');
    const again = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm fs-btn-ghost" type="button">Look again</button>');
    progGrp.append(plist, pmsg, row('Check which programs are installed', again, 'fs-prefs-run'));

    const outGrp = grp('Agents outside FormSocial');
    const seg = el(`<div class="fs-seg is-quiet" role="group" aria-label="Agents outside FormSocial">${CHOICES.map((c) => `<button type="button" data-v="${c.v}" aria-pressed="false">${c.label}</button>`).join('')}</div>`);
    const segNote = note('');
    const outMsg = note('');
    outGrp.append(row('They may make changes', seg), segNote, outMsg);

    const termGrp = grp('Terminals');
    const sw = el<HTMLInputElement>('<input class="fs-switch" type="checkbox" aria-label="Allow terminals from other computers">');
    termGrp.append(row('Allow terminals when FormSocial is reached from another computer', sw, 'fs-prefs-check'),
      note('A terminal runs programs on the server as the account FormSocial runs under. Anyone who opens one can read every file and key FormSocial keeps. Leave this off unless FormSocial runs on a server you reach only through a private network.', 'fs-set-warn'));
    const termMsg = note('');
    termGrp.append(termMsg);

    const olGrp = grp('Ollama');
    const ol = el<HTMLInputElement>('<input class="fs-input is-mono" type="text" list="fs-set-ollama" spellcheck="false" placeholder="llama3.1" aria-label="Ollama model">');
    const dl = el('<datalist id="fs-set-ollama"></datalist>');
    const olMsg = note('');
    olGrp.append(row('Model for the chat', ol), dl, olMsg);

    const tokGrp = grp('Connect an outside agent');
    const make = el<HTMLButtonElement>(`<button class="fs-btn fs-btn-sm" type="button">${icon('key', 14)}Make a token for an agent...</button>`);
    const box = el(`<div class="fs-set-token" hidden>
  <p class="fs-note">This is the only time the token is shown. Put it in the agent's settings now.</p>
  <div class="fs-set-inline"><code class="fs-set-code fs-mono" data-k="token"></code><button class="fs-btn fs-btn-sm" type="button" data-copy="token">${icon('copy', 14)}Copy</button></div>
  <p class="fs-note">Set these two lines where the agent runs:</p>
  <div class="fs-set-inline"><pre class="fs-set-code fs-mono" data-k="env"></pre><button class="fs-btn fs-btn-sm" type="button" data-copy="env">${icon('copy', 14)}Copy</button></div>
</div>`);
    const tokMsg = note('');
    tokGrp.append(row('A token lets an agent such as Claude Code use FormSocial as you', make, 'fs-prefs-run'), box, tokMsg);

    const toolGrp = grp('What agents can do');
    const search = el<HTMLLabelElement>(`<label class="fs-search">${icon('search', 14)}<input type="search" placeholder="Find a tool" aria-label="Find a tool"></label>`);
    const tcount = note('');
    const tlist = el('<div class="fs-list fs-set-tools"></div>');
    toolGrp.append(search, tcount, tlist);
    const tourGrp = grp('Agent dock');
    const tour = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm" type="button">Show agent dock tour again</button>');
    const tourMsg = note('The short tour shows by itself only the first time the agent dock opens.');
    tour.addEventListener('click', () => {
      const open = document.documentElement.getAttribute('data-ft-dock') === 'open';
      setDockTourSeen(open);
      setText(tourMsg, open ? 'The tour starts now.' : 'The tour starts the next time you open the agent dock.');
      if (open) document.dispatchEvent(new Event(TOUR_AGAIN));
    });
    tourGrp.append(row('Agent dock tour', tour, 'fs-prefs-run'), tourMsg);
    setHidden(tourGrp, !owner);
    root.append(progGrp, tourGrp, outGrp, termGrp, olGrp, assistantGroup(ctx), tokGrp, toolGrp);

    if (!owner) { for (const b of Array.from(seg.children) as HTMLButtonElement[]) setDisabled(b, true); setDisabled(sw, true); setDisabled(ol, true); say(outMsg, ownerOnly); say(termMsg, ownerOnly); }

    let values: Record<string, string> = {};
    const paintChoice = (): void => {
      const v = CHOICES.some((c) => c.v === values['mcp.outside_agents']) ? (values['mcp.outside_agents'] as string) : 'ask';
      for (const b of Array.from(seg.children) as HTMLElement[]) { const on = b.dataset.v === v; setClass(b, 'is-on', on); b.setAttribute('aria-pressed', String(on)); }
      setText(segNote, CHOICES.find((c) => c.v === v)?.text ?? '');
      setChecked(sw, values['agents.remote_terminals'] === 'on');
      setValue(ol, values['ollama.model'] ?? '');
    };
    const write = async (k: string, v: string, msg: HTMLElement): Promise<void> => {
      say(msg, 'Saving...');
      try { const out = await settingsApi.write({ [k]: v }); values = out.values; say(msg, 'Saved.'); } catch (e) { say(msg, errText(e), true); }
      paintChoice();
    };
    seg.addEventListener('click', (e) => { const b = (e.target as HTMLElement).closest<HTMLElement>('button[data-v]'); if (b?.dataset.v) void write('mcp.outside_agents', b.dataset.v, outMsg); });
    sw.addEventListener('change', () => void write('agents.remote_terminals', sw.checked ? 'on' : 'off', termMsg));
    ol.addEventListener('change', () => void write('ollama.model', ol.value.trim(), olMsg));

    const loadPrograms = async (fresh: boolean): Promise<void> => {
      say(pmsg, 'Looking for agent programs...');
      let list: Array<{ id: string; p: Program }> = [];
      try {
        const out = await api.get<Record<string, unknown>>(`${ROUTES.dock}/agents${fresh ? '?fresh=1' : ''}`);
        list = PROGRAMS.filter((id) => out[id]).map((id) => ({ id, p: out[id] as Program }));
        say(pmsg, '');
      } catch (e) {
        try {
          const out = await api.get<{ programs: Array<Program & { id: string }> }>(`${ROUTES.agents}/programs${fresh ? '?fresh=1' : ''}`);
          list = out.programs.map((p) => ({ id: p.id, p }));
          say(pmsg, '');
        } catch { say(pmsg, errText(e, 'The list of agent programs could not be read.'), true); }
      }
      patchList(plist, list, {
        key: (x) => x.id,
        create: (x) => { const n = el(`<div class="fs-row"><span class="fs-row-icon">${icon('agent', 16)}</span><span class="fs-row-main"><span class="fs-row-title"></span><span class="fs-row-sub"></span></span><span class="fs-row-meta"><span class="fs-badge"></span></span></div>`); paintProg(n, x.p); return n; },
        update: (n, x) => paintProg(n, x.p),
      });
    };
    const paintProg = (n: HTMLElement, p: Program): void => {
      setText(q(n, '.fs-row-title'), `${p.title}${p.version ? ` ${p.version}` : ''}`);
      const sub = p.installed ? (p.finding === 'broken' ? `Found but it does not start. ${p.said ?? ''}` : p.signedIn === false ? 'Installed, not signed in' : 'Installed') : `Not installed. ${p.install || p.how || ''}`;
      setText(q(n, '.fs-row-sub'), sub.trim());
      setTitle(q(n, '.fs-row-sub'), sub.trim());
      const b = q(n, '.fs-badge');
      b.dataset.st = p.installed && p.finding !== 'broken' ? 'ok' : p.finding === 'broken' ? 'failed' : 'unchecked';
      setText(b, p.installed && p.finding !== 'broken' ? 'Found' : p.finding === 'broken' ? 'Broken' : 'Missing');
    };
    again.addEventListener('click', () => void loadPrograms(true));

    let tools: Tool[] = [];
    const paintTools = (): void => {
      const t = q<HTMLInputElement>(search, 'input').value.trim().toLowerCase();
      const shown = tools.filter((x) => !t || `${x.name} ${x.title} ${x.description}`.toLowerCase().includes(t));
      setText(tcount, `${tools.length} tools, ${tools.filter((x) => x.read_only).length} of them only read.${t ? ` ${shown.length} match.` : ''}`);
      patchList(tlist, shown, {
        key: (x) => x.name,
        create: (x) => {
          const n = el('<div class="fs-row fs-set-tool"><span class="fs-row-main"><span class="fs-row-title fs-mono"></span><span class="fs-row-sub"></span></span><span class="fs-badge"></span></div>');
          setText(q(n, '.fs-row-title'), x.name);
          setText(q(n, '.fs-row-sub'), x.title || x.description);
          setTitle(n, x.description);
          const b = q(n, '.fs-badge');
          b.dataset.st = x.read_only ? 'ok' : 'changes';
          setText(b, x.read_only ? 'Reads' : 'Changes');
          return n;
        },
        update: () => undefined,
      });
    };
    q(search, 'input').addEventListener('input', paintTools);

    let addr = '';
    make.addEventListener('click', () => {
      void ctx.prompt('Make a token for an agent', 'Claude Code', { label: 'Name it', okLabel: 'Make token', note: 'The name helps you know later which agent has it.' }).then(async (label) => {
        if (!label) return;
        try {
          const out = await api.post<{ token: string; note: string }>(`${ROUTES.auth}/tokens`, { label });
          const url = addr ? `http://${addr}` : location.origin;
          setText(q(box, '[data-k="token"]'), out.token);
          setText(q(box, '[data-k="env"]'), `FORMSOCIAL_MCP_URL=${url}\nFORMSOCIAL_MCP_TOKEN=${out.token}`);
          setHidden(box, false);
          say(tokMsg, `Token "${label}" made.`);
        } catch (e) { say(tokMsg, errText(e), true); }
      });
    });
    box.addEventListener('click', (e) => {
      const k = (e.target as HTMLElement).closest<HTMLElement>('[data-copy]')?.dataset.copy;
      if (!k) return;
      const text = q(box, `[data-k="${k}"]`).textContent ?? '';
      navigator.clipboard.writeText(text).then(() => ctx.toast('Copied.')).catch(() => ctx.toast('The browser did not allow copying. Select the text and copy it.', 'error'));
    });

    const loadAll = async (): Promise<void> => {
      const [st, env, tl, ollama] = await Promise.allSettled([
        settingsApi.read(), settingsApi.env(), api.get<{ tools: Tool[] }>(`${ROUTES.agents}/tools`), api.get<{ models?: Array<string | { name?: string }>; model?: string }>(`${ROUTES.agents}/ollama/status`),
      ]);
      if (st.status === 'fulfilled') values = st.value.values;
      if (env.status === 'fulfilled') addr = env.value.find((i) => i.name === 'FORMSOCIAL_ADDR')?.value ?? '';
      paintChoice();
      if (tl.status === 'fulfilled') { tools = tl.value.tools; paintTools(); } else say(tcount, errText(tl.reason), true);
      if (ollama.status === 'fulfilled') {
        const names = (ollama.value.models ?? []).map((m) => (typeof m === 'string' ? m : m.name ?? '')).filter(Boolean);
        dl.replaceChildren(...names.map((m) => { const o = document.createElement('option'); o.value = m; return o; }));
        if (!ol.placeholder || ollama.value.model) ol.placeholder = ollama.value.model || 'llama3.1';
        say(olMsg, names.length ? `${names.length} models found in Ollama.` : 'Ollama gave no models. Pull one with "ollama pull" first.');
      } else say(olMsg, 'Ollama could not be reached. The chat in the agent panel needs it running.');
      void loadPrograms(false);
    };
    reload = () => void loadAll();
    void loadAll();
  };

  return { id: 'agents', title: 'Agents', icon: 'agent', order: 50, mount, show: () => reload() };
}
