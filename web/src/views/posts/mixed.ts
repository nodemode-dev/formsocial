import { api } from '../../api/client';
import { ROUTES } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { anyDialogOpen, Dialog } from '../../ui/kit/dialogs';
import { el, q, setHidden, setText } from '../../ui/kit/dom';
import { sentence } from './shared';

interface Mixed { asset_id: string; name: string; folder: string; posts: Array<{ id: string; title: string }> }

function row(c: ViewContext, dialog: Dialog, m: Mixed): HTMLElement {
  const node = el(`<div class="fs-mixed-row">
  <p class="fs-mixed-text"></p>
  <div class="fs-mixed-links"></div>
  <p class="fs-note" role="status" data-k="msg" hidden></p>
</div>`);
  setText(q(node, '.fs-mixed-text'), m.folder
    ? `This post holds a ${m.name} that is not the one in its folder ${m.folder}.`
    : `The same ${m.name} is on posts from different folders. Check which post it belongs to and take it off the others.`);
  const links = q(node, '.fs-mixed-links');
  for (const p of m.posts) {
    const a = el<HTMLAnchorElement>('<a class="fs-link"></a>');
    a.href = `#/posts/${encodeURIComponent(p.id)}`;
    setText(a, p.title || 'Untitled post');
    a.addEventListener('click', () => dialog.close());
    links.append(a);
  }
  const post = m.posts[0];
  if (m.folder && post) {
    const fix = el<HTMLButtonElement>('<button class="fs-btn fs-btn-sm" type="button">Use the file from the folder</button>');
    links.append(fix);
    fix.addEventListener('click', () => {
      const msg = q(node, '[data-k="msg"]');
      dialog.frame.focus();
      fix.disabled = true;
      void api.post(`${ROUTES.importer}/mixed/fix`, { post_id: post.id, asset_id: m.asset_id }).then(() => {
        setText(msg, "The post now holds its folder's file.");
      }).catch((e: unknown) => {
        fix.disabled = false;
        setText(msg, `Nothing was changed. ${sentence(e)}`);
        c.toast(`Nothing was changed. ${sentence(e)}`, 'error');
      }).finally(() => setHidden(msg, false));
    });
  }
  return node;
}

export async function tellMixed(c: ViewContext): Promise<void> {
  if (c.user.role !== 'owner') return;
  let list: Mixed[];
  try { list = (await api.get<{ mixed: Mixed[] }>(`${ROUTES.importer}/mixed`)).mixed; } catch { return; }
  if (!list.length) return;
  const show = (): void => {
    if (anyDialogOpen()) { window.setTimeout(show, 3000); return; }
    const dialog = new Dialog('Check the files on these posts', 560);
    const note = el('<p class="fs-note"></p>');
    setText(note, 'An earlier version of the folder import matched files by name, so a post could get the file of another post. Nothing has been changed. This list is shown once.');
    const rows = el('<div class="fs-mixed-list"></div>');
    for (const m of list) rows.append(row(c, dialog, m));
    dialog.body.append(note, rows);
    dialog.button('Close', 'primary', () => dialog.close());
    dialog.onClose = () => { void api.post(`${ROUTES.importer}/mixed/seen`).catch(() => undefined); };
    dialog.open(dialog.frame);
  };
  show();
}
