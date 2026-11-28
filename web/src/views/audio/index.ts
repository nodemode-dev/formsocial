import './audio.css';
import { api } from '../../api/client';
import { ROUTES, type Script } from '../../api/types';
import type { View, ViewCommand, ViewContext } from '../../ui/frame/api';
import { registerSettings } from '../settings/index';
import { openDictionary } from './dictionary';
import { Workspace } from './workspace';

let ws: Workspace | null = null;
let ctxRef: ViewContext | null = null;

const has = (): boolean => !!ws?.st.script;
const status = (): Script['status'] | '' => ws?.st.script?.status ?? '';

const commands: ViewCommand[] = [
  { id: 'script-draft', label: 'Set Script Back to Draft', icon: 'edit', run: () => void ws?.setStatus('proposed'), enabled: () => has() && status() !== 'proposed' },
  { id: 'script-approve', label: 'Approve Script', icon: 'approve', run: () => void ws?.setStatus('approved'), enabled: () => has() && status() === 'proposed' },
  { id: 'voice-beat', label: 'Voice This Beat', icon: 'mic', keys: ['Mod+Enter'], run: () => { const id = ws?.st.selected; if (id) void ws?.generateBeat(id); }, enabled: () => !!ws?.st.selected },
  { id: 'voice-all', label: 'Voice All Beats', icon: 'mic', keys: ['Shift+Mod+Enter'], run: () => void ws?.voiceAll(), enabled: has },
  { id: 'voice-retry', label: 'Try Again', icon: 'refresh', run: () => ws?.runRetry(), enabled: () => !!ws?.canRetry },
  { id: 'take-choose', label: 'Choose Take...', icon: 'check', run: () => ws?.openSelectedTakes(), enabled: () => !!ws && ws.st.takes.length > 0 },
  { id: 'sfx-add', label: 'Add Sound Effect...', icon: 'spark', run: () => ws?.focusSection('sfx'), enabled: () => !!ws?.st.post },
  { id: 'music-add', label: 'Add Music...', icon: 'music', run: () => ws?.focusSection('music'), enabled: () => !!ws?.st.post },
  { id: 'mix-open', label: 'Mix...', icon: 'sliders', run: () => ws?.focusSection('mix'), enabled: () => !!ws?.st.post },
  { id: 'render-video', label: 'Render Every Size', icon: 'film', keys: ['Shift+Mod+E'], run: () => void ws?.renders.renderAll(), enabled: () => !!ws?.st.post },
  { id: 'voices-open', label: 'Voices...', icon: 'waveform', global: true, run: () => { if (ws?.st.script) ws.header.focusVoice(); else ctxRef?.openPrefs('elevenlabs'); } },
  { id: 'dictionary-open', label: 'Pronunciation Dictionary...', icon: 'caption', global: true, run: () => openDictionary((t, k) => ctxRef?.toast(t, k)) },
];

export const view: View = {
  id: 'audio',
  title: 'Audio',
  icon: 'audio',
  nav: {
    count: async () => {
      if (ws) return ws.notVoiced();
      try {
        const out = await api.get<{ scripts: Script[] }>(ROUTES.scripts);
        return out.scripts.filter((s) => s.status === 'proposed' || s.status === 'approved').length;
      } catch { return 0; }
    },
  },
  commands,
  setup(ctx) {
    ctxRef = ctx;
    registerSettings(ctx);
  },
  mount(root, ctx) {
    ws = new Workspace(ctx);
    root.append(ws.root);
    ws.list.paint();
    ws.start();
  },
  show(rest) { ws?.show(rest); },
  hide() { ws?.hide(); },
  reload() { ws?.reload(); },
};
