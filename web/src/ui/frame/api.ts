import type { on } from '../../api/client';
import type { Principal } from '../../api/types';
import type { Command, Commands } from '../kit/commands';
import type { PromptOptions } from '../kit/dialogs';
import type { IconName } from '../kit/icons';
import type { ToastAction, ToastKind } from '../kit/toast';

export type { Command, Commands, IconName, Principal, PromptOptions, ToastAction, ToastKind };

export interface NavInfo {
  section?: string;
  order?: number;
  count?: () => Promise<number> | number;
}

export interface ViewCommand extends Command {
  global?: boolean;
}

export interface PrefsSection {
  id: string;
  title: string;
  icon: IconName;
  order: number;
  mount(root: HTMLElement): void;
  show?(): void;
}

export interface OpenTab {
  id: string;
  title: string;
  viewId: string;
  rest?: string;
  saving?: boolean;
}

export interface ViewContext {
  user: Principal;
  commands: Commands;
  toast(text: string, kind?: ToastKind, action?: ToastAction): void;
  confirm(title: string, text: string, okLabel?: string, danger?: boolean): Promise<boolean>;
  prompt(title: string, value?: string, opts?: PromptOptions): Promise<string | null>;
  openPrefs(section?: string): void;
  setTitle(text: string): void;
  setStatus(text: string, warn?: boolean): void;
  setBusy(text: string | null): void;
  openTab(tab: OpenTab): void;
  closeTab(id: string): void;
  registerPrefsSection(section: PrefsSection): void;
  go(viewId: string, rest?: string): void;
  on: typeof on;
  refreshChrome(): void;
  refreshNav(): void;
}

export interface View {
  id: string;
  title: string;
  icon: IconName;
  mount(root: HTMLElement, ctx: ViewContext): void;
  show?(rest: string): void;
  hide?(): void;
  nav?: NavInfo;
  commands?: ViewCommand[];
  inspector?: (root: HTMLElement) => void;
  setup?(ctx: ViewContext): void;
  reload?(): void;
}

export interface StartOptions {
  mountDock?: (slot: HTMLElement, user: Principal) => void;
}
