import type { Job, Mix, Model, Post, Script, Take, Voice } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import type { RenderRow, SpeechStatus, Tooling, Usage } from './data';

export interface AudioState {
  scripts: Script[];
  voiceTakes: Map<string, Take>;
  script: Script | null;
  post: Post | null;
  takes: Take[];
  postTakes: Take[];
  voices: Voice[];
  models: Model[];
  modelsSource?: string;
  status: SpeechStatus | null;
  usage: Usage | null;
  mix: Mix | null;
  renders: RenderRow[];
  tooling: Tooling | null;
  jobs: Map<string, Job>;
  speeds: Map<string, number>;
  selected: string;
  fit: boolean;
}

export interface Hub {
  ctx: ViewContext;
  st: AudioState;
  keyMissing(): boolean;
  takeById(id: string): Take | undefined;
  generateBeat(beatId: string): Promise<void>;
  voiceAll(): Promise<void>;
  choose(takeId: string): Promise<void>;
  reject(takeId: string): Promise<void>;
  saveLine(beatId: string, line: string): Promise<boolean>;
  select(beatId: string): void;
  openTakes(beatId: string, anchor: HTMLElement, fromKeyboard: boolean): void;
  openKeySettings(): void;
  refreshPostTakes(): void;
  refreshMix(): void;
  refreshRenders(): void;
  rememberFailure(retry: () => Promise<void>): void;
}

export const newState = (): AudioState => ({
  scripts: [], voiceTakes: new Map(), script: null, post: null, takes: [], postTakes: [], voices: [], models: [],
  status: null, usage: null, mix: null, renders: [], tooling: null, jobs: new Map(), speeds: new Map(), selected: '', fit: true,
});

export const NO_KEY = 'Add your ElevenLabs key in Settings first. Scripts and beats still work without it.';
