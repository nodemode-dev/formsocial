import { ROUTES, type ApiFailure, type Topic } from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  constructor(status: number, failure: ApiFailure) {
    super(failure.message);
    this.status = status;
    this.code = failure.code;
  }
}

type Body = Record<string, unknown> | unknown[] | FormData | undefined;

async function request<T>(method: string, path: string, body?: Body, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (signal) init.signal = signal;
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  const res = await fetch(path, init);
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = null;
    }
  }
  if (!res.ok) {
    const failure = (parsed as { error?: ApiFailure } | null)?.error ?? { code: "http_" + res.status, message: res.statusText || "the request failed" };
    throw new ApiError(res.status, failure);
  }
  return parsed as T;
}

export const api = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>("GET", path, undefined, signal),
  post: <T>(path: string, body?: Body) => request<T>("POST", path, body ?? {}),
  put: <T>(path: string, body?: Body) => request<T>("PUT", path, body ?? {}),
  patch: <T>(path: string, body?: Body) => request<T>("PATCH", path, body ?? {}),
  del: <T>(path: string) => request<T>("DELETE", path),
};

type Listener = (data: unknown) => void;

const listeners = new Map<Topic, Set<Listener>>();
let source: EventSource | null = null;

function open(): void {
  if (source) return;
  source = new EventSource(ROUTES.events, { withCredentials: true });
  for (const topic of listeners.keys()) attach(topic);
}

function attach(topic: Topic): void {
  source?.addEventListener(topic, (ev) => {
    let data: unknown = null;
    try {
      data = JSON.parse((ev as MessageEvent<string>).data);
    } catch {
      return;
    }
    for (const fn of listeners.get(topic) ?? []) fn(data);
  });
}

export function on<T>(topic: Topic, fn: (data: T) => void): () => void {
  let set = listeners.get(topic);
  if (!set) {
    set = new Set();
    listeners.set(topic, set);
    if (source) attach(topic);
  }
  const wrapped = fn as Listener;
  set.add(wrapped);
  open();
  return () => set.delete(wrapped);
}
