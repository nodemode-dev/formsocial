import { termuxAllow, termuxCheck, termuxRun, termuxState } from "./android";
import { providersApi, providersChanged, type ProvidersState } from "./api/providers";
import type { DockAppTab } from "./dock/adapter";
import { dockIcon } from "./dock/icons";
import { el, q, setDisabled, setHidden, setText } from "./ui/kit/dom";

const toBase = (typed: string): string => {
  let a = typed.trim().replace(/\/+$/, "");
  if (a && !/^https?:\/\//i.test(a)) a = `http://${a}`;
  return a && !/\/v1$/.test(a) ? `${a}/v1` : a;
};
const shown = (base: string): string => base.replace(/\/v1$/, "");

export function ollamaTab(openSettings: () => void): DockAppTab {
  return {
    id: "ollama-address",
    label: "Ollama",
    icon: dockIcon("ollama", 14),
    mount: (pane) => {
      const box = el('<div class="fs-own"></div>');
      const form = el<HTMLFormElement>('<form class="fs-own-address"><label for="fs-ollama-address">Server address</label><input id="fs-ollama-address" class="fs-dock-input" type="url" inputmode="url" autocomplete="off" spellcheck="false" placeholder="http://192.168.1.20:11434"><button type="submit" class="fs-dock-btn">Show its models</button></form>');
      const address = q<HTMLInputElement>(form, "input");
      const show = q<HTMLButtonElement>(form, "button");
      const say = el('<p class="fs-dock-note" aria-live="polite">Ollama on a computer on your network, or in Termux on this device, is reached by its address. The model you choose answers in the Chat tab.</p>');
      const list = el('<div class="fs-own-list"></div>');
      const settings = el<HTMLButtonElement>('<button type="button" class="fs-dock-btn">Assistant settings</button>');
      const bar = el('<div class="fs-own-buttons"></div>');
      bar.append(settings);
      box.append(form, say, list, bar);
      pane.append(box);
      settings.addEventListener("click", openSettings);
      const rows = new Map<string, { row: HTMLElement; use: HTMLButtonElement }>();
      let state: ProvidersState | null = null;
      const paint = (models: string[]): void => {
        const keep = new Set(models);
        for (const [m, r] of rows) if (!keep.has(m)) { r.row.remove(); rows.delete(m); }
        const e = state?.providers.list.find((x) => x.id === "ollama");
        for (const m of models) {
          let r = rows.get(m);
          if (!r) {
            const row = el('<div class="fs-own-row"><span class="fs-own-name"></span><button type="button" class="fs-dock-btn"></button></div>');
            setText(q(row, ".fs-own-name"), m);
            const use = q<HTMLButtonElement>(row, "button");
            use.addEventListener("click", () => void choose(m));
            r = { row, use };
            rows.set(m, r);
            list.append(row);
          }
          const on = !!state?.assistant.enabled && state?.providers.active === "ollama" && e?.model === m;
          setText(r.use, on ? "In use" : "Use");
          setDisabled(r.use, on);
        }
      };
      const save = async (change: (s: ProvidersState) => ProvidersState["providers"], enable = false): Promise<void> => {
        const s = state ?? (await providersApi.get());
        const next = await providersApi.save(change(s), enable ? { enabled: true } : s.assistant);
        state = next;
        providersChanged(next);
      };
      const choose = async (model: string): Promise<void> => {
        try {
          await save((s) => ({ active: "ollama", list: s.providers.list.map((x) => (x.id === "ollama" ? { ...x, model } : x)) }), true);
          paint([...rows.keys()]);
          setText(say, `The assistant now answers with ${model}. Ask it in the Chat tab.`);
        } catch (err) {
          setText(say, err instanceof Error ? err.message : String(err));
        }
      };
      const check = async (): Promise<void> => {
        const base = toBase(address.value);
        if (!base) return;
        setDisabled(show, true);
        setText(say, `Asking Ollama at ${shown(base)}.`);
        try {
          await save((s) => ({ ...s.providers, list: s.providers.list.map((x) => (x.id === "ollama" ? { ...x, base_url: base } : x)) }));
          const models = (await providersApi.models("ollama")).models.map((m) => m.id);
          address.value = shown(base);
          paint(models);
          setText(say, models.length ? "Choose the model the assistant uses." : `Ollama at ${shown(base)} has no models yet. Run ollama pull there, then show its models again.`);
        } catch {
          setText(say, `Nothing answers at ${shown(base)}. Start Ollama there, or change the address.`);
        } finally {
          setDisabled(show, false);
        }
      };
      form.addEventListener("submit", (ev) => { ev.preventDefault(); void check(); });
      providersApi.get().then((s) => {
        state = s;
        const e = s.providers.list.find((x) => x.id === "ollama");
        if (e && !address.value) address.value = shown(e.base_url);
      }).catch(() => undefined);
    },
  };
}

const TERMUX_AGENTS: ReadonlyArray<{ bin: string; label: string }> = [
  { bin: "claude", label: "Claude Code" },
  { bin: "codex", label: "Codex" },
  { bin: "opencode", label: "OpenCode" },
  { bin: "grok", label: "Grok Build" },
];

export function termuxTab(): DockAppTab {
  return {
    id: "termux",
    label: "Termux agents",
    icon: dockIcon("termux", 14),
    mount: (pane) => {
      const box = el('<div class="fs-own"></div>');
      const say = el('<p class="fs-dock-note" aria-live="polite"></p>');
      const steps = el('<ol class="fs-own-steps" hidden><li><span>Allow FormSocial to run commands in Termux.</span> <button type="button" class="fs-dock-btn">Allow</button></li><li><span>In Termux, run this line once, then check again:</span> <code>echo allow-external-apps=true &gt;&gt; ~/.termux/termux.properties &amp;&amp; termux-reload-settings</code></li></ol>');
      const allow = q<HTMLButtonElement>(steps, "button");
      const list = el('<div class="fs-own-list"></div>');
      const rows = TERMUX_AGENTS.map((a) => {
        const row = el('<div class="fs-own-row" hidden><span class="fs-own-name"></span><button type="button" class="fs-dock-btn">Start</button></div>');
        setText(q(row, ".fs-own-name"), a.label);
        q<HTMLButtonElement>(row, "button").addEventListener("click", () => {
          void termuxRun(a.bin).then((ok) => { if (!ok) setText(say, `${a.label} could not be started in Termux.`); });
        });
        list.append(row);
        return { a, row };
      });
      const again = el<HTMLButtonElement>('<button type="button" class="fs-dock-btn">Check again</button>');
      const bar = el('<div class="fs-own-buttons"></div>');
      bar.append(again);
      box.append(say, steps, list, bar);
      pane.append(box);
      const check = async (): Promise<void> => {
        setText(say, "Looking for Termux.");
        const st = await termuxState();
        if (!st.installed) {
          setHidden(steps, true);
          for (const { row } of rows) setHidden(row, true);
          setText(say, "Claude Code, Codex, OpenCode and Grok Build run on this device inside Termux. Install Termux from F-Droid or GitHub, then check again.");
          return;
        }
        setDisabled(allow, st.permission);
        if (!st.permission) {
          setHidden(steps, false);
          for (const { row } of rows) setHidden(row, true);
          setText(say, "Termux is installed. Two steps let FormSocial start agents in it:");
          return;
        }
        setText(say, "Asking Termux which agents it has.");
        const got = await termuxCheck();
        if (!got.ok) {
          setHidden(steps, false);
          setText(say, "Termux did not answer. The second step below may be missing.");
          return;
        }
        setHidden(steps, true);
        for (const { a, row } of rows) setHidden(row, !got.found.includes(a.bin));
        setText(say, got.found.length ? "Agents start in a new Termux session. Each one asks you to sign in the first time. Their MCP server is FormSocial on this device." : "Termux has none of Claude Code, Codex, OpenCode or Grok Build yet. Install one inside Termux, then check again.");
      };
      allow.addEventListener("click", () => void termuxAllow().then(() => check()));
      again.addEventListener("click", () => void check());
      void check();
    },
  };
}
