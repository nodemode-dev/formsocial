import './posts.css';
import { api } from '../../api/client';
import { ROUTES, type Asset, type Post, type Variant } from '../../api/types';
import { el, setHidden } from '../../ui/kit/dom';
import type { View, ViewCommand, ViewContext } from '../../ui/frame/api';
import { reviewActions } from '../review/actions';
import { ImportDialog, NewPostDialog } from './dialogs';
import { Editor } from './editor';
import { PostInspector } from './inspector';
import { Library } from './library';
import { stopAll } from './media';
import { tellMixed } from './mixed';
import { focus, forgetDetail, saveText, sentence, summary } from './shared';

let ctx: ViewContext | null = null;
let host: HTMLElement | null = null;
let library: Library | null = null;
let inspector: PostInspector | null = null;
let newDlg: NewPostDialog | null = null;
let importDlg: ImportDialog | null = null;
const editors = new Map<string, Editor>();
let current: Editor | null = null;
let visible = false;
const scroll = { lib: 0, ed: new Map<string, number>() };

const tabId = (id: string): string => `post:${id}`;

function scroller(): HTMLElement | null { return host?.closest<HTMLElement>('.fs-view') ?? host; }

function editorFor(id: string): Editor {
  let ed = editors.get(id);
  if (ed || !ctx || !host) return ed as Editor;
  const c = ctx;
  ed = new Editor(id, c, {
    requestReview: (pid) => reviewActions.request(c, pid),
    changed: (p) => {
      if (current?.id === p.id && visible) { focus.status = p.status; inspector?.set(p); c.setTitle(p.title || 'Untitled post'); c.refreshChrome(); }
      c.openTab({ id: tabId(p.id), title: p.title || 'Untitled post', viewId: 'posts', rest: p.id, saving: editors.get(p.id)?.busy ?? false });
    },
    tab: (p, saving) => c.openTab({ id: tabId(p.id), title: p.title || 'Untitled post', viewId: 'posts', rest: p.id, saving }),
  });
  editors.set(id, ed);
  host.append(ed.root);
  void ed.load();
  return ed;
}

function showLibrary(status?: string): void {
  if (!library) return;
  if (current) { const sc = scroller(); if (sc) scroll.ed.set(current.id, sc.scrollTop); current.hide(); current = null; }
  const was = !library.root.hidden;
  setHidden(library.root, false);
  library.show(status);
  if (!was) { const sc = scroller(); if (sc) sc.scrollTop = scroll.lib; }
  focus.view = ''; focus.postId = ''; focus.status = '';
  inspector?.set(null);
  ctx?.setTitle('Posts');
}

function showEditor(id: string): void {
  if (!library || !ctx) return;
  const sc = scroller();
  if (!library.root.hidden && sc) scroll.lib = sc.scrollTop;
  setHidden(library.root, true);
  library.visible = false;
  const ed = editorFor(id);
  if (current && current !== ed) { if (sc) scroll.ed.set(current.id, sc.scrollTop); current.hide(); }
  const fresh = current !== ed;
  current = ed;
  ed.show();
  if (fresh && sc) sc.scrollTop = scroll.ed.get(id) ?? 0;
  focus.view = 'posts'; focus.postId = id; focus.status = ed.post?.status ?? '';
  inspector?.set(ed.post);
  ctx.setTitle(ed.post?.title || 'Post');
  if (ed.post) ctx.openTab({ id: tabId(id), title: ed.post.title || 'Untitled post', viewId: 'posts', rest: id, saving: ed.busy });
  void reviewActions.load(id).then(() => ctx?.refreshChrome());
}

async function newPost(): Promise<void> {
  if (!ctx) return;
  newDlg ??= new NewPostDialog();
  const p = await newDlg.ask();
  if (p) ctx.go('posts', p.id);
  else if (location.hash === '#/posts/new') history.replaceState(null, '', '#/posts');
}

function openImport(): void {
  if (!ctx) return;
  if (ctx.user.role !== 'owner') { ctx.toast('Only the owner can import folders and files from the server.', 'error'); return; }
  importDlg ??= new ImportDialog();
  importDlg.onDone = () => library?.reload();
  importDlg.show();
}

async function importFiles(files: File[]): Promise<void> {
  const c = ctx;
  if (!c) return;
  const media = files.filter((f) => /^(video|image)\//.test(f.type));
  if (!media.length) { c.toast('Drop video or picture files to start a post from them.', 'error'); return; }
  const first = media[0] as File;
  try {
    const p = await api.post<Post>(ROUTES.posts, { title: first.name.replace(/\.[^.]+$/, '').replace(/[-_]+/g, ' '), app_id: '', series: '', caption: '', publish_at: 0 });
    c.go('posts', p.id);
    const ed = editorFor(p.id);
    await ed.clips.uploadFiles(media);
  } catch (e) { c.toast(`The new post was not created. ${sentence(e)}`, 'error'); }
}

async function duplicate(): Promise<void> {
  const c = ctx;
  const src = current?.post;
  if (!c || !src || !current) return;
  await current.flush();
  try {
    const p = await api.post<Post>(ROUTES.posts, { title: `${src.title} (copy)`, app_id: src.app_id, series: src.series, caption: src.caption, publish_at: 0 });
    for (const v of current.variants.variants()) await api.post<Variant>(`${ROUTES.posts}/${p.id}/variants`, { platform: v.platform, label: v.label, body: v.body, link: v.link, asset_id: v.asset_id });
    for (const a of (src.assets ?? []) as Asset[]) await api.post(`${ROUTES.posts}/${p.id}/assets`, { asset_id: a.id, role: a.role || 'clip' });
    c.toast('The copy is open. It starts as a draft.');
    c.go('posts', p.id);
  } catch (e) { c.toast(`The copy is not complete. ${sentence(e)}`, 'error'); }
}

async function remove(): Promise<void> {
  const c = ctx;
  const p = current?.post;
  if (!c || !p) return;
  if (!(await c.confirm('Delete this post?', `"${p.title || 'Untitled post'}" and its variants go away for good. Its clips stay in the media library.`, 'Delete post', true))) return;
  try {
    await api.del(`${ROUTES.posts}/${encodeURIComponent(p.id)}`);
    dropEditor(p.id);
    c.toast('The post is deleted.');
  } catch (e) { c.toast(`The post is still there. ${sentence(e)}`, 'error'); }
}

function dropEditor(id: string): void {
  const ed = editors.get(id);
  forgetDetail(id);
  if (!ed) return;
  editors.delete(id);
  ed.root.remove();
  const wasCurrent = current === ed;
  if (wasCurrent) current = null;
  ctx?.closeTab(tabId(id));
  if (wasCurrent && visible && location.hash.startsWith(`#/posts/${id}`)) ctx?.go('posts');
}

function exportJson(): void {
  const p = current?.post;
  if (!p || !current) return;
  saveText(`${slug(p.title)}.json`, JSON.stringify({ ...p, variants: current.variants.variants() }, null, 2), 'application/json');
}

function exportCaptions(): void {
  const p = current?.post;
  if (!p || !current) return;
  const parts = [`# ${p.title}`, '', p.caption, ''];
  for (const v of current.variants.variants()) parts.push(`## ${v.platform}${v.label ? ` · ${v.label}` : ''}`, '', v.body, ...(v.link ? ['', v.link] : []), '');
  saveText(`${slug(p.title)}-captions.txt`, parts.join('\n'));
}

const slug = (s: string): string => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 60) || 'post';
const ed = (): Editor | null => (visible ? current : null);
const st = (): string => ed()?.post?.status ?? '';

const commands: ViewCommand[] = [
  { id: 'import', label: 'Import...', icon: 'upload', keys: ['Mod+I'], global: true, run: (params) => {
    const files = params?.files;
    if (Array.isArray(files) && files.length) { void importFiles(files.filter((f): f is File => f instanceof File)); return; }
    openImport();
  } },
  { id: 'folders-connect', label: 'Connect a Folder...', icon: 'upload', global: true, run: () => openImport() },
  { id: 'find-posts', label: 'Find Posts', icon: 'search', keys: ['Shift+Mod+F'], global: true, run: () => { ctx?.go('posts'); window.setTimeout(() => library?.focusSearch(), 0); } },
  { id: 'post-open', label: 'Open Post...', icon: 'posts', keys: ['Mod+O'], global: true, run: () => { ctx?.go('posts'); window.setTimeout(() => library?.focusSearch(), 0); } },
  { id: 'post-version', label: 'Save Version', icon: 'check', keys: ['Mod+S'], enabled: () => !!ed(), run: () => { void ed()?.flush().then((ok) => ctx?.toast(ok ? 'Everything is saved.' : 'Some changes are not saved. Look for the message on the post.', ok ? 'info' : 'error')); } },
  { id: 'post-duplicate', label: 'Duplicate Post', icon: 'copy', enabled: () => !!ed()?.post, run: () => void duplicate() },
  { id: 'post-delete', label: 'Delete Post...', icon: 'trash', enabled: () => !!ed()?.post, run: () => void remove() },
  { id: 'post-archive', label: 'Archive Post', enabled: () => !!st() && st() !== 'archived', run: () => void ed()?.move('archived') },
  { id: 'post-restore', label: 'Restore', enabled: () => st() === 'archived', run: () => void ed()?.move('draft') },
  { id: 'post-schedule', label: 'Schedule...', icon: 'calendar', enabled: () => st() === 'approved', run: () => ed()?.focusWhen() },
  { id: 'post-unschedule', label: 'Unschedule', enabled: () => st() === 'scheduled', run: () => void ed()?.move('approved') },
  { id: 'variant-new', label: 'New Variant', icon: 'plus', keys: ['Alt+Mod+V'], enabled: () => !!ed()?.post, run: () => ed()?.variants.openAddMenu() },
  { id: 'post-platforms', label: 'Platforms...', enabled: () => !!ed()?.post, run: () => ed()?.variants.openAddMenu() },
  { id: 'variant-duplicate', label: 'Duplicate Variant', icon: 'copy', enabled: () => !!ed()?.variants.current(), run: () => ed()?.variants.duplicate() },
  { id: 'variant-delete', label: 'Delete Variant', icon: 'trash', enabled: () => !!ed()?.variants.current(), run: () => void ed()?.variants.remove() },
  { id: 'post-check-lengths', label: 'Check Lengths', enabled: () => !!ed()?.post, run: () => { void ed()?.variants.checkAll().then((t) => ctx?.toast(t)); } },
  { id: 'export-post-json', label: 'Post as JSON', icon: 'download', enabled: () => !!ed()?.post, run: () => exportJson() },
  { id: 'export-captions', label: 'Captions as Text', icon: 'download', enabled: () => !!ed()?.post, run: () => exportCaptions() },
];

async function countOpen(): Promise<number> {
  const s = await summary();
  return (s.statuses.draft ?? 0) + (s.statuses.in_review ?? 0);
}

export const view: View = {
  id: 'posts',
  title: 'Posts',
  icon: 'posts',
  nav: { count: countOpen },
  commands,
  setup(c) { ctx = c; void tellMixed(c); },
  mount(root, c) {
    ctx = c;
    host = el('<div class="fs-posts"></div>');
    root.append(host);
    library = new Library(c, { newPost: () => void newPost(), importer: openImport });
    host.append(library.root);
    c.on<{ id?: string; post_id?: string; deleted?: boolean; app?: unknown }>('post', (d) => {
      const id = d?.id ?? d?.post_id ?? '';
      if (!id) { if (d?.app) library?.reload(); return; }
      forgetDetail(id);
      if (d.deleted) { dropEditor(id); void library?.refreshPost(id, true); return; }
      const e = editors.get(id);
      if (e) void e.refresh().then(() => { if (current === e) inspector?.refresh(e.post); });
      void library?.refreshPost(id, false);
    });
    c.on<{ change?: string; asset?: { id?: string } }>('asset', (d) => {
      const aid = d?.asset?.id;
      if (!aid) return;
      for (const e of editors.values()) if ((e.post?.assets ?? []).some((a) => a.id === aid)) void e.refresh();
    });
    const touch = (pid: string | undefined): void => { if (pid && current?.id === pid) inspector?.refresh(current.post); };
    c.on<{ post_id?: string }>('take', (d) => touch(d?.post_id));
    c.on<{ post_id?: string }>('render', (d) => touch(d?.post_id));
    c.on<{ post_id?: string }>('review', (d) => touch(d?.post_id));
    window.addEventListener('beforeunload', (e) => { for (const x of editors.values()) if (x.busy) { void x.flush(); e.preventDefault(); return; } });
  },
  inspector(root) {
    if (!ctx) return;
    inspector = new PostInspector(root, ctx);
    if (current?.post) inspector.set(current.post);
  },
  show(rest) {
    visible = true;
    const parts = rest.split('/').filter(Boolean).map(decodeURIComponent);
    if (parts[0] === 'new') { showLibrary(); void newPost(); }
    else if (parts[0] === 'status') showLibrary(parts[1] ?? '');
    else if (parts[0]) showEditor(parts[0]);
    else showLibrary();
    ctx?.refreshChrome();
  },
  hide() {
    visible = false;
    if (library) library.visible = false;
    if (current) { const sc = scroller(); if (sc) scroll.ed.set(current.id, sc.scrollTop); stopAll(current.root); void current.flush(); }
    if (focus.view === 'posts') { focus.view = ''; focus.postId = ''; focus.status = ''; }
  },
  reload() {
    library?.reload();
    for (const e of editors.values()) if (!e.busy) void e.refresh();
  },
};

