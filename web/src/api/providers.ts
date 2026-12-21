import { api } from "./client";

export interface ProviderEntry { id: string; kind: "preset" | "custom"; name: string; base_url: string; model: string; key_ref: string }
export interface Preset { id: string; name: string; base_url: string; local: boolean }
export interface ProvidersState {
  providers: { active: string; list: ProviderEntry[] };
  assistant: { enabled: boolean };
  presets: Preset[];
  keys?: { store: string; backend: string };
  has_key: Record<string, boolean>;
  key_last4?: Record<string, string>;
  error: string;
}

const BASE = "/api/providers";
const enc = encodeURIComponent;

export const providersApi = {
  get: () => api.get<ProvidersState>(BASE),
  save: (providers: ProvidersState["providers"], assistant: ProvidersState["assistant"]) => api.put<ProvidersState>(BASE, { providers, assistant }),
  setKey: (id: string, key: string) => api.put<ProvidersState>(`${BASE}/${enc(id)}/key`, { key }),
  models: (id: string) => api.get<{ models: Array<{ id: string; messages: boolean }> }>(`${BASE}/${enc(id)}/models`),
};

export const PROVIDERS_EVENT = "formsocial:providers";
export const providersChanged = (s: ProvidersState): void => {
  document.dispatchEvent(new CustomEvent<ProvidersState>(PROVIDERS_EVENT, { detail: s }));
};
