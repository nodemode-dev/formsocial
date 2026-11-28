import { api } from '../../api/client';
import type { PrefsSection, ViewContext } from '../../ui/frame/api';
import { el, setChecked, setDisabled, setText } from '../../ui/kit/dom';
import { errText, grp, note, ownerOnly, row, say, settingsApi, value } from './rows';

interface LinkStatus { available: boolean; public_url: string; message: string }

const SWITCHES: Array<{ key: string; label: string; on: string; text: string; warn?: boolean; defaultOn?: boolean }> = [
  { key: 'publish.dry_run', label: 'Dry run every publish', on: 'on', text: 'When this is on, FormSocial prepares every post and shows what would happen, but sends nothing to any platform.' },
  { key: 'publish.members', label: 'Let members publish', on: 'on', text: 'When this is off, only the owner can press Publish. Members can still write, voice and review.' },
  { key: 'recipes.scheduler', label: 'Run recipes at publish time', on: 'on', defaultOn: true, text: 'FormSocial checks every 30 seconds for scheduled posts whose time has come and starts the recipes that wait for it. Turn it off to stop that until you turn it on again.' },
  { key: 'hooks.allow_private', label: 'Let webhooks reach private addresses', on: 'on', warn: true, text: 'Webhooks normally go only to public https addresses and to this computer. Turning this on lets them reach addresses inside your own network too, such as a router or another server. Anyone who can make a webhook could then poke at those machines, so leave it off unless you need it.' },
];

export function publishingSection(ctx: ViewContext): PrefsSection {
  const owner = ctx.user.role === 'owner';
  let reload: () => void = () => undefined;

  const mount = (root: HTMLElement): void => {
    const g1 = grp('Publishing and recipes');
    const msg = note('');
    const boxes = new Map<string, HTMLInputElement>();
    for (const s of SWITCHES) {
      const sw = el<HTMLInputElement>('<input class="fs-switch" type="checkbox">');
      sw.setAttribute('aria-label', s.label);
      if (!owner) setDisabled(sw, true);
      boxes.set(s.key, sw);
      g1.append(row(s.label, sw, 'fs-prefs-check'), note(s.text, s.warn ? 'fs-set-warn' : ''));
    }
    g1.append(msg);
    if (!owner) g1.append(note(ownerOnly));

    const g2 = grp('Public address');
    const addr = value('Reading...');
    const state = value('', false);
    const linkMsg = note('');
    g2.append(row('Address', addr), row('Media links', state), linkMsg,
      note('Set FORMSOCIAL_PUBLIC_URL to the https address people use to reach this server, for example https://social.example.com, then restart FormSocial. Instagram and Threads fetch the video from that address.'));
    root.append(g1, g2);

    let values: Record<string, string> = {};
    const paint = (): void => {
      for (const s of SWITCHES) {
        const v = (values[s.key] ?? '').toLowerCase();
        const on = s.defaultOn ? v !== 'off' : v === s.on;
        const sw = boxes.get(s.key);
        if (sw) setChecked(sw, on);
      }
    };
    for (const s of SWITCHES) {
      boxes.get(s.key)?.addEventListener('change', (e) => {
        const on = (e.target as HTMLInputElement).checked;
        say(msg, 'Saving...');
        void settingsApi.write({ [s.key]: on ? 'on' : 'off' }).then((out) => { values = out.values; say(msg, 'Saved.'); paint(); }, (err: unknown) => { say(msg, errText(err), true); paint(); });
      });
    }
    const load = async (): Promise<void> => {
      const [st, links] = await Promise.allSettled([settingsApi.read(), api.get<LinkStatus>('/api/publish/links/status')]);
      if (st.status === 'fulfilled') { values = st.value.values; paint(); } else say(msg, errText(st.reason, 'The settings could not be read. Reopen Settings to try again.'), true);
      if (links.status === 'fulfilled') {
        setText(addr, links.value.public_url || 'Not set');
        setText(state, links.value.available ? 'Working' : 'Not available');
        say(linkMsg, links.value.message);
      } else {
        setText(addr, 'Not known');
        setText(state, '');
        say(linkMsg, errText(links.reason, 'The public address could not be read.'), true);
      }
    };
    reload = () => void load();
    void load();
  };

  return { id: 'publishing', title: 'Publishing', icon: 'publish', order: 45, mount, show: () => reload() };
}
