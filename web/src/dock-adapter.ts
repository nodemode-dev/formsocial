import "./dock/dock.css";
import "./styles/dock-tokens.css";
import type { DockAdapter, DockAgentStatus, DockChannel, DockChatEngine, DockChatEvent, DockChatStatus, DockChatHandlers, DockErrorKind, DockKind, DockProgramStatus, DockTerminal } from "./dock/adapter";
import { Dock } from "./dock/dock";
import { onAndroid } from "./android";
import { ollamaTab, termuxTab } from "./dock-tabs";
import { DOCK_KEY, TOUR_AGAIN, dockTourAsked, setDockTourSeen } from "./dock-tour";
import { anyDialogOpen } from "./ui/kit/dialogs";

type Extra = "opencode" | "antigravity" | "grok" | "ollama";
type Program = "claude" | "codex" | "cursor" | Extra;
type Provider = "claude" | "ollama" | "assistant";

type DockUser = { user_id: string; name: string; role: string };

const KINDS: Array<DockKind | Extra> = ["shell", "claude", "codex", "opencode", "grok", "cursor", "antigravity", "ollama", "chat"];
const PROGRAMS: Program[] = ["claude", "codex", "opencode", "grok", "cursor", "antigravity", "ollama"];
const LABELS: Partial<Record<Program, string>> = { ollama: "Ollama", opencode: "OpenCode", grok: "Grok Build" };
const CHAT_BASE: Record<Provider, string> = { claude: "/api/claude/chat", ollama: "/api/agents/ollama/chat", assistant: "/api/agents/assistant/chat" };
const CHAT_NAME: Record<Provider, string> = { claude: "Claude Code", ollama: "Ollama", assistant: "the assistant" };
const DOCK_EVENT = "formsocial:dock";
const INSTALL_EVENT = "formsocial:dock-install";

interface TermInfo { id: string; title: string; kind: string; alive: boolean; cwd?: string }
interface Part { kind: "text" | "tool"; text?: string; id?: string; name?: string; input?: string; status?: string }
interface Meta { seconds?: number; turns?: number; cost_usd?: number; input_tokens?: number; output_tokens?: number }
interface Msg { role: "user" | "assistant"; text?: string; note?: string; parts?: Part[]; error?: string; meta?: Meta }
interface Usage { input: number; output: number; cost_usd: number; context: number; window: number; model: string }
interface ChatState { busy: boolean; session: string; messages: Msg[]; live?: Msg; usage: Usage }
interface Availability { contract: string; kinds: string[]; chat: string; code: string; reason: string }
interface ProgramInfo { installed?: boolean; version?: string | null; install?: string; signedIn?: boolean | null; finding?: string; said?: string; label?: string }

const NO_USAGE: Usage = { input: 0, output: 0, cost_usd: 0, context: 0, window: 0, model: "" };

class DockError extends Error {
  readonly status: number;
  readonly code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function failure(res: Response): Promise<DockError> {
  let code = `http_${res.status}`;
  let message = res.statusText || "The request failed.";
  try {
    const body = (await res.json()) as { error?: { code?: string; message?: string } };
    if (body.error?.code) code = body.error.code;
    if (body.error?.message) message = body.error.message;
  } catch {
    return new DockError(res.status, code, message);
  }
  return new DockError(res.status, code, message);
}

async function call(method: string, path: string, body?: unknown): Promise<Response> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new DockError(0, "unreachable", "FormSocial did not answer. Check that it is still running, then try again.");
  }
  if (!res.ok) throw await failure(res);
  return res;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await call(method, path, body);
  const text = await res.text();
  return (text ? JSON.parse(text) : {}) as T;
}

function tokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(n >= 100_000 ? 0 : 1)}k`;
  return String(n);
}

function record(info: TermInfo): DockTerminal<Extra> {
  const known = ["claude", "codex", "opencode", "grok", "cursor", "antigravity", "ollama"] as const;
  const kind = (known as readonly string[]).includes(info.kind) ? (info.kind as (typeof known)[number]) : "shell";
  return { id: info.id, title: info.title, alive: info.alive, kind, ...(info.cwd ? { tip: info.cwd } : {}) };
}

function errorKind(err: unknown): DockErrorKind | null {
  if (!(err instanceof DockError)) return null;
  if (err.status === 0) return "unreachable";
  if (err.code === "claude_missing" || err.code === "agent_missing" || err.code === "ollama_missing" || err.code === "assistant_off") return "notInstalled";
  if (err.code === "busy") return "busy";
  if (err.status === 404 && err.code === "not_found" && err.message === "no such endpoint") return "oldEngine";
  if (err.code === "terminal_off" || err.code === "owner_only" || err.code === "session_only" || err.status === 401 || err.status === 403) return "refused";
  return null;
}

function channel(id: string): DockChannel {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${proto}//${location.host}/api/terminal/${encodeURIComponent(id)}/attach`);
  ws.binaryType = "arraybuffer";
  const queued: string[] = [];
  let data: (d: string | Uint8Array) => void = () => undefined;
  let exit: () => void = () => undefined;
  let closed: () => void = () => undefined;
  const push = (raw: string): void => {
    if (ws.readyState === WebSocket.OPEN) ws.send(raw);
    else if (ws.readyState === WebSocket.CONNECTING) queued.push(raw);
  };
  ws.onopen = () => {
    for (const raw of queued.splice(0)) ws.send(raw);
  };
  ws.onmessage = (m: MessageEvent<ArrayBuffer | string>) => {
    if (typeof m.data !== "string") {
      data(new Uint8Array(m.data));
      return;
    }
    try {
      if ((JSON.parse(m.data) as { type?: string }).type === "exit") exit();
    } catch {
      return;
    }
  };
  ws.onclose = () => closed();
  return {
    send: (text) => push(JSON.stringify({ type: "input", data: text })),
    resize: (cols, rows) => push(JSON.stringify({ type: "resize", cols, rows })),
    onData: (handler) => {
      data = handler;
    },
    onExit: (handler) => {
      exit = handler;
    },
    onClose: (handler) => {
      closed = handler;
    },
    close: () => {
      ws.onclose = null;
      ws.onmessage = null;
      ws.close();
    },
  };
}

function context(): string {
  const route = location.hash.replace(/^#\/?/, "");
  return route ? `FormSocial window: ${route}` : "FormSocial window: home";
}

function chatEngine(provider: Provider, programs: () => Promise<DockAgentStatus<Extra> | null>): DockChatEngine {
  const base = CHAT_BASE[provider];
  let handlers: DockChatHandlers | null = null;
  let seq = 0;
  let block: string | null = null;
  let totals: Usage = { ...NO_USAGE };
  const running = new Set<string>();
  const emit = (e: DockChatEvent): void => handlers?.event(e);
  const meter = (u: Partial<Usage>, reply = -1): void => {
    totals = { ...totals, ...u };
    const parts: string[] = [];
    if (totals.model && provider !== "claude") parts.push(totals.model);
    if (totals.context) parts.push(`Memory ${tokens(totals.context)}${totals.window ? ` / ${tokens(totals.window)}` : ""}`);
    if (reply >= 0) parts.push(`Reply ${tokens(reply)} tokens`);
    if (totals.input || totals.output) parts.push(`Chat ${tokens(totals.input + totals.output)} tokens${totals.cost_usd ? ` · $${totals.cost_usd.toFixed(totals.cost_usd < 1 ? 3 : 2)}` : ""}`);
    emit({ type: "meter", text: parts.join(" · "), high: totals.window > 0 && totals.context / totals.window > 0.8 });
  };
  const delta = (text: string): void => {
    if (!text) return;
    if (!block) {
      block = `b${++seq}`;
      emit({ type: "block", id: block, kind: "text" });
    }
    emit({ type: "delta", id: block, text });
  };
  const tool = (id: string, name: string, input: string): void => {
    block = null;
    running.add(id);
    emit({ type: "tool", id, name, summary: input });
  };
  const toolDone = (id: string, error: boolean): void => {
    if (!running.delete(id)) return;
    emit({ type: "tool_result", id, text: "", error });
  };
  const part = (p: Part): void => {
    if (p.kind === "text") {
      delta(p.text ?? "");
      return;
    }
    const id = p.id || `t${++seq}`;
    tool(id, p.name ?? "", p.input ?? "");
    if (p.status && p.status !== "running") toolDone(id, p.status === "error");
  };
  const finish = (error: string, meta: Meta | undefined): void => {
    block = null;
    for (const id of [...running]) toolDone(id, false);
    let line = "";
    if (meta && meta.seconds !== undefined) {
      const used = (meta.input_tokens ?? 0) + (meta.output_tokens ?? 0);
      line = `${meta.seconds} s${meta.turns ? ` · ${meta.turns} steps` : ""}${used ? ` · ${tokens(used)} tokens` : ""}${meta.cost_usd ? ` · $${meta.cost_usd.toFixed(3)}` : ""}`;
    }
    emit({ type: "result", ok: !error, text: error, ...(line ? { meta: line } : {}) });
  };
  const user = (text: string, note: string): void => {
    block = null;
    emit({ type: "user", text, ...(note ? { note } : {}) });
  };
  const state = (busy: boolean, session: string | null): void => emit({ type: "state", running: true, state: busy ? "busy" : "idle", session });
  const replay = (s: ChatState): void => {
    emit({ type: "reset" });
    block = null;
    running.clear();
    totals = { ...NO_USAGE };
    for (const m of s.messages ?? []) {
      if (m.role === "user") {
        user(m.text ?? "", m.note ?? "");
        continue;
      }
      block = null;
      for (const p of m.parts ?? []) part(p);
      finish(m.error ?? "", m.meta);
    }
    if (s.live) {
      block = null;
      for (const p of s.live.parts ?? []) part(p);
    }
    meter(s.usage ?? {});
    state(s.busy, s.session || null);
  };
  const status = async (): Promise<DockChatStatus | null> => {
    try {
      if (provider === "assistant") {
        const [now, a] = await Promise.all([request<ChatState>("GET", base), request<{ ready: boolean; provider: string; model: string; said: string }>("GET", "/api/agents/assistant/status")]);
        return {
          installed: a.ready,
          version: null,
          signedIn: null,
          install: "",
          running: true,
          state: now.busy ? "busy" : "idle",
          session: null,
          lead: a.ready
            ? `Ask the assistant (${a.provider}, ${a.model}) about your posts. It works through FormSocial's tools, so every change shows here too.`
            : a.said || "The assistant is off. Turn it on in Settings, Agents, Assistant.",
        };
      }
      if (provider === "ollama") {
        const [now, o] = await Promise.all([request<ChatState>("GET", base), request<ProgramInfo & { model?: string }>("GET", "/api/agents/ollama/status")]);
        return {
          installed: o.installed === true,
          version: o.version ?? null,
          signedIn: null,
          install: o.installed ? "" : "ollama serve",
          running: true,
          state: now.busy ? "busy" : "idle",
          session: null,
          lead: o.installed
            ? `Ask Ollama${o.model ? ` (${o.model})` : ""} about your posts. It runs on the computer FormSocial runs on and works through FormSocial's tools, so every change shows here too.`
            : o.said || "Ollama did not answer on the computer FormSocial runs on.",
        };
      }
      const [agents, now] = await Promise.all([programs(), request<ChatState>("GET", base)]);
      const c = agents?.claude;
      return {
        installed: c ? c.installed : true,
        version: c?.version ?? null,
        signedIn: c?.signedIn ?? null,
        install: c?.install ?? "",
        running: true,
        state: now.busy ? "busy" : "idle",
        session: now.session || null,
        lead: "Ask Claude Code about your posts: draft a caption, tidy a script, check what is waiting for review. It works through FormSocial's tools and every change shows here too.",
      };
    } catch (e) {
      if (e instanceof DockError && e.status > 0) return { installed: true, version: null, signedIn: null, install: "", running: false, state: "idle", session: null, refused: e.message };
      return null;
    }
  };
  return {
    status,
    send: async (text) => {
      const res = await call("POST", base, { text, context: context() });
      void res.body?.pipeTo(new WritableStream()).catch(() => undefined);
    },
    subscribe: (h) => {
      handlers = h;
      h.open();
      const source = new EventSource(`${base}/events`);
      const on = (name: string, fn: (d: Record<string, unknown>) => void): void => {
        source.addEventListener(name, (ev) => {
          if (handlers !== h) return;
          try {
            fn(JSON.parse((ev as MessageEvent<string>).data) as Record<string, unknown>);
          } catch {
            return;
          }
        });
      };
      on("snapshot", (d) => replay(d as unknown as ChatState));
      on("start", (d) => {
        user(String(d.text ?? ""), String(d.note ?? ""));
        state(true, null);
      });
      on("delta", (d) => delta(String(d.text ?? "")));
      on("tool", (d) => tool(String(d.id ?? `t${++seq}`), String(d.name ?? ""), String(d.input ?? "")));
      on("toolDone", (d) => toolDone(String(d.id ?? ""), d.status === "error"));
      on("notice", (d) => emit({ type: "notice", text: String(d.text ?? "") }));
      on("usage", (d) => meter({ context: Number(d.context ?? 0), window: Number(d.window ?? 0) || totals.window }, Number(d.output ?? 0)));
      on("reset", () => {
        emit({ type: "reset" });
        block = null;
        running.clear();
        totals = { ...NO_USAGE };
        state(false, null);
      });
      on("done", (d) => {
        finish(String(d.error ?? ""), d.meta as Meta | undefined);
        if (d.usage) meter(d.usage as Usage);
        state(false, null);
      });
      source.onerror = () => {
        if (source.readyState !== EventSource.CLOSED || handlers !== h) return;
        handlers = null;
        h.close();
      };
      return () => {
        if (handlers === h) handlers = null;
        source.close();
      };
    },
    start: async (_mode, fresh) => {
      if (!fresh) return;
      await request("POST", `${base}/reset`);
      block = null;
      running.clear();
      totals = { ...NO_USAGE };
      emit({ type: "meter", text: "" });
      state(false, null);
    },
    stop: async () => {
      await request("POST", `${base}/cancel`);
    },
  };
}

function syncHeight(): void {
  const html = document.documentElement;
  const open = html.getAttribute("data-ft-dock") === "open";
  const h = Number(html.getAttribute("data-ft-dock-h"));
  const want = open ? `${h > 0 ? h : 280}px` : "0px";
  if (html.style.getPropertyValue("--dock-h") !== want) html.style.setProperty("--dock-h", want);
}

function relabel(root: HTMLElement, name: string): void {
  const fix = (): void => {
    for (const node of root.querySelectorAll<HTMLElement>(".ft-chat-status")) {
      const text = node.textContent ?? "";
      if (!text.startsWith("Claude Code")) continue;
      const next = `${name.charAt(0).toUpperCase()}${name.slice(1)}${text.slice("Claude Code".length)}`;
      node.textContent = next;
      node.title = next;
    }
  };
  new MutationObserver(fix).observe(root, { childList: true, subtree: true, characterData: true });
  fix();
}

async function start(slot: HTMLElement, user: DockUser): Promise<void> {
  const avail = await request<Availability>("GET", "/api/dock");
  const kinds = KINDS.filter((k) => avail.kinds.includes(k));
  syncHeight();
  if (!kinds.length) return;
  const provider: Provider = avail.chat === "claude" ? "claude" : avail.chat === "assistant" ? "assistant" : "ollama";
  const who = CHAT_NAME[provider];
  const settingsRoute = (): void => { location.hash = "#/settings"; };
  const own = onAndroid() ? [ollamaTab(settingsRoute), termuxTab()] : [];
  const programs = async (): Promise<DockAgentStatus<Extra> | null> => {
    if (!kinds.includes("shell")) return {};
    try {
      const r = await request<Partial<Record<Program, ProgramInfo>>>("GET", "/api/dock/agents");
      const out: DockAgentStatus<Extra> = {};
      for (const name of PROGRAMS) {
        const p = r[name];
        if (!p || !kinds.includes(name)) continue;
        const label = LABELS[name];
        const status: DockProgramStatus = { installed: p.installed === true, version: p.version ?? null, install: p.install ?? "", signedIn: p.signedIn ?? null, ...(label ? { label } : {}) };
        if (p.said && p.finding !== "runs") status.note = p.said;
        out[name] = status;
      }
      return out;
    } catch {
      return null;
    }
  };
  const ollamaChat = provider === "ollama";
  const notClaude = provider !== "claude";
  let dock: Dock<Extra> | null = null;
  const adapter: DockAdapter<Extra> = {
    words: { app: "FormSocial", noun: "posts", lead: `Ask ${who} about your posts.`, example: "draft a LinkedIn caption for the newest post" },
    strings: {
      terminal: "Agent panel",
      resize: "Resize the agent panel",
      hide: "Hide the agent panel",
      hideTitle: "Hide the agent panel ({chord}); programs keep running",
      chatAbout: `Chat with ${who} about your posts`,
      chatWith: `Chat with ${who}`,
      chatPlaceholder: provider === "claude" ? "Ask Claude about your posts (Enter to send)" : `Ask ${who} about your posts (Enter to send)`,
      askPlaceholder: provider === "claude" ? "Ask Claude Code to work on your posts" : `Ask ${who} about your posts`,
      outsideAgents: "Agent settings",
      offline: "FormSocial did not answer. Check that it is still running, then try again.",
      noAnswer: "This terminal did not connect. Close this tab and open it again.",
      oldEngine: "This FormSocial server cannot open agent tabs yet. Update it, then try again.",
      programMissing: "{program} is not on the computer FormSocial runs on yet. Install it there with one click, or run the command below; it asks you to sign in the first time.",
      ...(ollamaChat ? { notInstalled: "Ollama did not answer on the computer FormSocial runs on. Start it there with the command below, then try again." } : {}),
      ...(provider === "assistant" ? { notInstalled: "The assistant is not ready. Turn it on and choose a provider and a model in Settings, Agents, Assistant." } : {}),
      tourClose: "Skip",
      tourPanelTitle: "This is the agent panel",
      tourPanelBody: "This panel holds terminals, Claude Code, other agent programs and a chat, all running on the computer FormSocial runs on. It stays out of the way until you open it.",
    },
    placement: {
      mode: "own",
      storage: { key: DOCK_KEY },
      sizes: { minHeight: 160, minWidth: 320, defaultHeight: 280, defaultWidth: 420, maxHeightShare: 0.85, maxWidthShare: 0.6 },
      canDockRight: () => false,
    },
    tabs: () => ({ builtin: kinds, own }),
    classes: { iconButton: "fs-dock-icon-btn", button: "fs-dock-btn", primaryButton: "is-primary", input: "fs-dock-input", select: "fs-dock-input", note: "fs-dock-note" },
    t: (_key, english) => english,
    onTheme: (handler) => {
      new MutationObserver(handler).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-accent"] });
    },
    errors: { message: (err) => (err instanceof Error ? err.message : null), kind: errorKind },
    firstRun: () => {
      if (user.role !== "owner" || (notClaude && !dockTourAsked()) || anyDialogOpen()) return false;
      setDockTourSeen(true);
      return true;
    },
    terminal: {
      list: async () => {
        if (!kinds.includes("shell")) return [];
        const r = await request<{ terminals: TermInfo[] }>("GET", "/api/terminal");
        return r.terminals.map(record);
      },
      open: async (kind, o) => {
        if (kind === "claude" && o.prompt) {
          const tab = dock?.activeKind() === "claude" ? dock.activeTab() : null;
          return record(await request<TermInfo>("POST", "/api/claude/open", { prompt: `${o.prompt} (${context()})`, cols: o.cols, rows: o.rows, ...(tab ? { tab } : {}) }));
        }
        return record(await request<TermInfo>("POST", "/api/terminal", { kind, cols: o.cols, rows: o.rows, ...(o.resume ? { resume: o.resume } : {}) }));
      },
      restart: async (id) => {
        await request("POST", `/api/terminal/${encodeURIComponent(id)}/restart`);
      },
      close: async (id) => {
        await request("DELETE", `/api/terminal/${encodeURIComponent(id)}`);
      },
      channel,
      scrollback: 5000,
    },
    agentStatus: programs,
    ...(kinds.includes("shell") ? { install: async (kind: Program, o: { cols: number; rows: number }) => record(await request<TermInfo>("POST", "/api/agents/install", { kind, cols: o.cols, rows: o.rows })) } : {}),
    ...(kinds.includes("chat") ? { chat: chatEngine(provider, programs) } : {}),
    openSettings: () => {
      location.hash = "#/settings";
    },
  };
  const made = new Dock(adapter);
  dock = made;
  made.root.setAttribute("data-fs-chat", provider);
  made.onChange = syncHeight;
  made.onResize = syncHeight;
  if (notClaude) relabel(made.root, who);
  made.mount(slot);
  syncHeight();  document.addEventListener(DOCK_EVENT, () => made.toggle());
  document.addEventListener(TOUR_AGAIN, () => window.setTimeout(() => void made.guide(), 0));
  document.addEventListener(INSTALL_EVENT, (e) => {
    const kind = (e as CustomEvent<string>).detail;
    if (typeof kind === "string" && kinds.includes(kind as Program)) void made.install(kind);
  });
}

export function mountDock(slot: HTMLElement, user: DockUser): void {
  document.documentElement.style.setProperty("--dock-h", "0px");
  void start(slot, user).catch(() => {
    document.documentElement.style.setProperty("--dock-h", "0px");
  });
}
