import type { Command, Commands } from '../kit/commands';
import { desktopShell } from '../kit/dom';
import { offersDesktopTitlebar, setDesktopTitlebar, titlebarMode } from './caption';
import type { MenuDef, MenuItem } from '../kit/menu';
import { THEMES, readChoice, setTheme } from '../kit/themes';
import { zoomIn, zoomOut, zoomReset } from '../kit/ui-scale';
import type { View } from './api';

export const LABELS: Record<string, string> = {
  'home': 'Home', 'post-new': 'New Post', 'post-from-script': 'New Post from Script...', 'post-open': 'Open Post...', 'folders-connect': 'Connect a Folder...', 'import': 'Import...',
  'tab-close': 'Close Tab', 'tab-close-others': 'Close Other Tabs', 'post-duplicate': 'Duplicate Post', 'post-version': 'Save Version',
  'export-post-json': 'Post as JSON', 'export-captions': 'Captions as Text', 'export-audio-wav': 'Audio as WAV', 'export-audio-mp3': 'Audio as MP3', 'export-video-mp4': 'Video as MP4',
  'preferences': 'Settings...', 'sign-out': 'Sign Out',
  'undo': 'Undo', 'redo': 'Redo', 'cut': 'Cut', 'copy': 'Copy', 'paste': 'Paste', 'select-all': 'Select All',
  'find-in-post': 'Find in Post', 'find-posts': 'Find Posts', 'post-archive': 'Archive Post', 'post-delete': 'Delete Post...',
  'zoom-in': 'Zoom In', 'zoom-out': 'Zoom Out', 'zoom-reset': 'Actual Size',
  'toggle-nav': 'Show Navigation', 'toggle-inspector': 'Show Inspector', 'nav-mini': 'Compact Navigation', 'tab-next': 'Next Tab', 'tab-prev': 'Previous Tab',
  'command-palette': 'Find a Command...', 'accent-pick': 'Accent and Theme...',
  'variant-new': 'New Variant', 'variant-duplicate': 'Duplicate Variant', 'variant-delete': 'Delete Variant', 'post-platforms': 'Platforms...', 'post-check-lengths': 'Check Lengths',
  'post-request-review': 'Request Review', 'review-approve': 'Approve', 'review-request-changes': 'Request Changes', 'review-withdraw': 'Withdraw Review',
  'comment-add': 'Add Comment', 'comment-next': 'Next Comment', 'comment-resolve': 'Resolve Comment', 'post-schedule': 'Schedule...', 'post-unschedule': 'Unschedule', 'post-restore': 'Restore',
  'script-draft': 'Draft Script', 'script-approve': 'Approve Script', 'voice-beat': 'Voice This Beat', 'voice-all': 'Voice All Beats', 'voice-retry': 'Try Again', 'take-choose': 'Choose Take',
  'sfx-add': 'Add Sound Effect...', 'music-add': 'Add Music...', 'mix-open': 'Mix...', 'render-video': 'Render Video', 'voices-open': 'Voices...', 'dictionary-open': 'Pronunciation Dictionary...', 'elevenlabs-credits': 'ElevenLabs Credits',
  'publish-preview': 'Preview...', 'publish-now': 'Publish Now...', 'publish-variant': 'Publish This Variant...', 'publish-schedule': 'Schedule...', 'accounts-open': 'Accounts...', 'accounts-check': 'Check Accounts', 'publish-history': 'Publish History',
  'agent-chat': 'Chat with an Agent', 'claude-code': 'Claude Code', 'toggle-dock': 'Terminal and Agents', 'terminal-new': 'New Terminal', 'agent-activity': 'Agent Activity',
  'agents-ask': 'Ask', 'agents-allowed': 'Allowed', 'agents-blocked': 'Blocked', 'agent-connect': 'Connect an Agent...', 'mcp-copy': 'Copy MCP Address',
  'help': 'FormSocial Help', 'shortcuts': 'Keyboard Shortcuts', 'changes': 'What Changed', 'report-problem': 'Report a Problem...', 'about': 'About FormSocial',
  'reload-data': 'Reload Data', 'account-password': 'Change Password...',
};

export const SUGGESTED_KEYS: Record<string, string[]> = {
  'post-open': ['Mod+O'], 'import': ['Mod+I'], 'post-version': ['Mod+S'], 'undo': ['Mod+Z'], 'redo': ['Shift+Mod+Z'],
  'find-in-post': ['Mod+F'], 'find-posts': ['Shift+Mod+F'], 'variant-new': ['Alt+Mod+V'], 'post-request-review': ['Shift+Mod+R'],
  'review-approve': ['Shift+Mod+A'], 'comment-add': ['Alt+Mod+M'], 'voice-beat': ['Mod+Enter'], 'voice-all': ['Shift+Mod+Enter'],
  'render-video': ['Shift+Mod+E'], 'publish-now': ['Shift+Mod+U'],
};

export const fallbackLabel = (id: string): string | undefined => LABELS[id];

const INSTALLS: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', opencode: 'OpenCode', grok: 'Grok Build', cursor: 'Cursor', antigravity: 'Antigravity' };

export interface FrameActions {
  views(): View[];
  current(): string;
  go(id: string, rest?: string): void;
  palette(): void;
  shortcuts(): void;
  about(): void;
  prefs(section?: string): void;
  toggleNav(): void;
  navShown(): boolean;
  toggleMini(): void;
  navMini(): boolean;
  toggleInspector(): void;
  inspectorShown(): boolean;
  inspectorAvailable(): boolean;
  toggleDock(): void;
  dockOpen(): boolean;
  signOut(): void;
  reload(): void;
  closeTab(): void;
  closeOtherTabs(): void;
  stepTab(dir: 1 | -1): void;
  tabCount(): number;
  activeTab(): boolean;
  toast(text: string): void;
}

const GO_KEYS = ['Alt+Mod+1', 'Alt+Mod+2', 'Alt+Mod+3', 'Alt+Mod+4', 'Alt+Mod+5', 'Alt+Mod+6', 'Alt+Mod+7', 'Alt+Mod+8', 'Alt+Mod+9'];

function editing(): HTMLInputElement | HTMLTextAreaElement | null {
  const a = document.activeElement;
  return a instanceof HTMLInputElement || a instanceof HTMLTextAreaElement ? a : null;
}

export function frameCommands(f: FrameActions): Command[] {
  const goCmds: Command[] = f.views().filter((v) => v.id !== 'home').map((v, i) => {
    const keys = GO_KEYS[i];
    return { id: `go-${v.id}`, label: v.title, icon: v.icon, group: 'View', run: () => f.go(v.id), checked: () => f.current() === v.id, ...(keys ? { keys: [keys] } : {}) };
  });
  const installs: Command[] = Object.entries(INSTALLS).map(([kind, name]) => ({ id: `install-${kind}`, label: `Install ${name}`, icon: 'terminal', group: 'Agents',
    run: () => { document.dispatchEvent(new CustomEvent('formsocial:dock-install', { detail: kind })); } }));
  const themes: Command[] = Object.entries(THEMES).map(([id, th]) => ({ id: `theme-${id}`, label: th.label, group: 'Appearance', run: () => setTheme(id), checked: () => readChoice().theme === id }));
  return [
    { id: 'home', label: 'Home', icon: 'home', keys: ['Shift+Mod+H'], run: () => f.go('home'), checked: () => f.current() === 'home' },
    { id: 'post-new', label: 'New Post', icon: 'plus', keys: ['Alt+Mod+N'], run: () => f.go('posts', 'new'), enabled: () => f.views().some((v) => v.id === 'posts') },
    ...goCmds,
    { id: 'command-palette', label: 'Find a Command...', icon: 'commandPalette', keys: ['Mod+K', 'Shift+Mod+P'], run: () => f.palette() },
    { id: 'toggle-nav', label: 'Show Navigation', icon: 'sidebar', keys: ['Mod+B'], run: () => f.toggleNav(), checked: () => f.navShown() },
    { id: 'nav-mini', label: 'Compact Navigation', icon: 'sidebar', run: () => f.toggleMini(), checked: () => f.navMini(), enabled: () => f.navShown() },
    { id: 'toggle-inspector', label: 'Show Inspector', icon: 'inspector', keys: ['Alt+Mod+I'], run: () => f.toggleInspector(), checked: () => f.inspectorShown(), enabled: () => f.inspectorAvailable() },
    { id: 'toggle-dock', label: 'Terminal and Agents', icon: 'terminal', keys: ['Mod+J'], run: () => f.toggleDock(), checked: () => f.dockOpen() },
    { id: 'agent-chat', label: 'Chat with an Agent', icon: 'chat', keys: ['Alt+Mod+J'], run: () => { if (!f.dockOpen()) f.toggleDock(); } },
    { id: 'zoom-in', label: 'Zoom In', group: 'View', keys: ['Mod+='], run: () => { void zoomIn(); } },
    { id: 'zoom-out', label: 'Zoom Out', group: 'View', keys: ['Mod+-'], run: () => { void zoomOut(); } },
    { id: 'zoom-reset', label: 'Actual Size', group: 'View', keys: ['Mod+0'], run: () => { void zoomReset(); } },
    { id: 'preferences', label: 'Settings...', icon: 'settings', keys: ['Mod+,'], run: () => f.prefs() },
    { id: 'accent-pick', label: 'Accent and Theme...', icon: 'palette', run: () => f.prefs('appearance') },
    { id: 'elevenlabs-credits', label: 'ElevenLabs Credits', icon: 'waveform', run: () => f.prefs('elevenlabs') },
    { id: 'accounts-open', label: 'Accounts...', icon: 'users', run: () => f.prefs('accounts') },
    { id: 'sign-out', label: 'Sign Out', icon: 'signOut', run: () => f.signOut() },
    { id: 'about', label: 'About FormSocial', icon: 'info', run: () => f.about() },
    { id: 'shortcuts', label: 'Keyboard Shortcuts', icon: 'keyboard', keys: ['Mod+/'], run: () => f.shortcuts() },
    { id: 'reload-data', label: 'Reload Data', icon: 'refresh', run: () => f.reload() },
    { id: 'tab-close', label: 'Close Tab', icon: 'close', keys: ['Alt+Mod+W'], run: () => f.closeTab(), enabled: () => f.activeTab() },
    { id: 'tab-close-others', label: 'Close Other Tabs', run: () => f.closeOtherTabs(), enabled: () => f.tabCount() > 1 },
    { id: 'tab-next', label: 'Next Tab', keys: ['Alt+Mod+Right'], run: () => f.stepTab(1), enabled: () => f.tabCount() > 0 },
    { id: 'tab-prev', label: 'Previous Tab', keys: ['Alt+Mod+Left'], run: () => f.stepTab(-1), enabled: () => f.tabCount() > 0 },
    { id: 'cut', label: 'Cut', keys: ['Mod+X'], run: () => { document.execCommand('cut'); } },
    { id: 'copy', label: 'Copy', keys: ['Mod+C'], run: () => { document.execCommand('copy'); } },
    { id: 'paste', label: 'Paste', keys: ['Mod+V'], enabled: () => !!editing() && !!navigator.clipboard?.readText, run: () => {
      const field = editing();
      if (!field) return;
      void navigator.clipboard.readText().then((text) => { field.focus(); field.setRangeText(text, field.selectionStart ?? field.value.length, field.selectionEnd ?? field.value.length, 'end'); field.dispatchEvent(new Event('input', { bubbles: true })); }).catch(() => f.toast('The browser did not allow pasting from the menu. Press the paste keys instead.'));
    } },
    { id: 'select-all', label: 'Select All', keys: ['Mod+A'], run: () => { const field = editing(); if (field) field.select(); else document.execCommand('selectAll'); } },
    { id: 'mcp-copy', label: 'Copy MCP Address', icon: 'copy', run: () => {
      const url = `${location.origin}/mcp`;
      void navigator.clipboard?.writeText(url).then(() => f.toast(`Copied ${url}`)).catch(() => f.toast(`The MCP address is ${url}`));
    } },
    { id: 'window-minimize', label: 'Minimize', group: 'Window', run: () => { void desktopShell()?.invoke('plugin:window|minimize', { label: 'main' }).catch(() => undefined); }, enabled: () => !!desktopShell() },
    { id: 'window-maximize', label: 'Maximize or Restore', group: 'Window', run: () => { void desktopShell()?.invoke('plugin:window|toggle_maximize', { label: 'main' }).catch(() => undefined); }, enabled: () => !!desktopShell() },
    { id: 'desktop-titlebar', label: "Use the Desktop's Titlebar", group: 'Window', description: "Linux: the desktop draws the window's titlebar and the menus sit in their own row under it.",
      run: () => { void setDesktopTitlebar(titlebarMode() !== 'desktop'); }, checked: () => titlebarMode() === 'desktop', enabled: () => offersDesktopTitlebar() },
    { id: 'assistant-settings', label: 'Assistant and Providers...', icon: 'settings', group: 'Agents', run: () => f.prefs('agents') },
    ...installs,
    ...themes,
  ];
}

export const NATIVE_COMBOS = new Set(['Mod+X', 'Mod+C', 'Mod+V', 'Mod+A']);

export function menuDefs(f: FrameActions): MenuDef[] {
  const viewItems = (): MenuItem[] => ['home', ...f.views().filter((v) => v.id !== 'home').map((v) => `go-${v.id}`)];
  return [
    { label: 'File', items: ['home', 'post-new', 'post-from-script', 'post-open', 'folders-connect', 'import', '-', 'tab-close', 'tab-close-others', '-', 'post-duplicate', 'post-version',
      { label: 'Export', items: ['export-post-json', 'export-captions', 'export-audio-wav', 'export-audio-mp3', 'export-video-mp4'] }, '-', 'preferences', '-', 'sign-out'] },
    { label: 'Edit', items: ['undo', 'redo', '-', 'cut', 'copy', 'paste', 'select-all', '-', 'find-in-post', 'find-posts', '-', 'post-archive', 'post-delete'] },
    { label: 'View', items: () => [...viewItems(), '-', 'toggle-nav', 'toggle-inspector', 'nav-mini', '-', 'tab-next', 'tab-prev', '-', 'zoom-in', 'zoom-out', 'zoom-reset', '-', 'command-palette', 'reload-data', '-',
      { label: 'Appearance', items: [...Object.keys(THEMES).map((id) => `theme-${id}`), '-', 'accent-pick'] }] },
    { label: 'Post', items: ['variant-new', 'variant-duplicate', 'variant-delete', '-', 'post-platforms', 'post-check-lengths', '-', 'post-request-review', 'review-approve', 'review-request-changes', 'review-withdraw', '-',
      'comment-add', 'comment-next', 'comment-resolve', '-', 'post-schedule', 'post-unschedule', '-', 'post-archive', 'post-restore'] },
    { label: 'Audio', items: ['script-draft', 'script-approve', '-', 'voice-beat', 'voice-all', 'voice-retry', 'take-choose', '-', 'sfx-add', 'music-add', '-', 'mix-open', 'render-video', '-', 'voices-open', 'dictionary-open', 'elevenlabs-credits'] },
    { label: 'Publish', items: ['publish-preview', 'publish-now', 'publish-variant', 'publish-schedule', '-', 'accounts-open', 'accounts-check', '-', 'publish-history'] },
    { label: 'Agents', items: ['agent-chat', 'claude-code', 'toggle-dock', 'terminal-new', '-', 'agent-activity', 'assistant-settings', '-', { label: 'Install', items: Object.keys(INSTALLS).map((kind) => `install-${kind}`) }, '-', { label: 'Outside Agents', items: ['agents-ask', 'agents-allowed', 'agents-blocked'] }, 'agent-connect', 'mcp-copy'] },
    { label: 'Window', items: ['window-minimize', 'window-maximize', '-', 'toggle-nav', 'toggle-inspector', 'toggle-dock', '-', 'tab-next', 'tab-prev', '-', 'desktop-titlebar'] },
    { label: 'Help', items: ['help', 'shortcuts', 'changes', '-', 'report-problem', '-', 'about'] },
  ];
}

export const PUBLISH_MORE: MenuItem[] = ['publish-preview', 'publish-variant', 'publish-schedule', '-', 'accounts-open', 'accounts-check', '-', 'publish-history'];
export const ACCOUNT_MENU: MenuItem[] = ['account-password', 'preferences', '-', 'sign-out'];

export function registerMissing(commands: Commands, list: Command[]): void {
  for (const c of list) if (!commands.get(c.id)) commands.add(c);
}
