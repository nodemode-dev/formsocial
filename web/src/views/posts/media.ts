import { ROUTES, type Asset } from '../../api/types';
import { el, q, setHidden, setStyleVar, setTitle } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';
import { fileUrl, posterUrl } from './shared';

export function playerBox(extraClass = ''): HTMLElement {
  const box = el(`<div class="fs-posts-player${extraClass ? ` ${extraClass}` : ''}"><img alt="" decoding="async" loading="lazy"><span class="fs-posts-player-none">${icon('film', 20)}</span><button class="fs-posts-play" type="button" aria-label="Play">${icon('play', 18)}</button></div>`);
  const img = q<HTMLImageElement>(box, 'img');
  img.addEventListener('load', () => setHidden(q(box, '.fs-posts-player-none'), true));
  img.addEventListener('error', () => { setHidden(img, true); setHidden(q(box, '.fs-posts-player-none'), false); });
  q(box, '.fs-posts-play').addEventListener('click', (e) => { e.stopPropagation(); play(box); });
  return box;
}

export function paintPlayer(box: HTMLElement, assetId: string, ratio: string, label: string, kind: Asset['kind'] = 'video'): void {
  setStyleVar(box, '--fs-posts-ratio', ratio);
  const btn = q<HTMLButtonElement>(box, '.fs-posts-play');
  btn.setAttribute('aria-label', `Play ${label}`);
  setTitle(btn, `Play ${label}`);
  setHidden(btn, kind === 'image' || !assetId);
  if (box.dataset.asset === assetId) return;
  box.dataset.asset = assetId;
  box.dataset.kind = kind;
  box.querySelector('video')?.remove();
  const img = q<HTMLImageElement>(box, 'img');
  setHidden(q(box, '.fs-posts-player-none'), false);
  if (assetId) { setHidden(img, false); img.src = posterUrl(assetId); } else { img.removeAttribute('src'); setHidden(img, true); }
}

export function play(box: HTMLElement): void {
  const id = box.dataset.asset;
  if (!id || box.dataset.kind === 'image') return;
  let v = box.querySelector('video');
  if (!v) {
    v = document.createElement('video');
    v.controls = true;
    v.playsInline = true;
    v.preload = 'metadata';
    const img = box.querySelector('img');
    if (img && !img.hidden) v.poster = img.src;
    v.src = fileUrl(id);
    box.append(v);
    setHidden(q(box, '.fs-posts-play'), true);
  }
  void v.play().catch(() => undefined);
  v.focus();
}

export function stopAll(root: ParentNode): void {
  for (const v of Array.from(root.querySelectorAll('video'))) v.pause();
}

export interface Upload { asset: Asset; warning?: string }

export function upload(file: File, progress: (share: number) => void): Promise<Upload> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', ROUTES.media);
    xhr.withCredentials = true;
    xhr.upload.addEventListener('progress', (e) => { if (e.lengthComputable) progress(e.loaded / e.total); });
    xhr.addEventListener('load', () => {
      let body: unknown = null;
      try { body = JSON.parse(xhr.responseText); } catch { body = null; }
      if (xhr.status >= 200 && xhr.status < 300 && body && typeof body === 'object' && 'asset' in body) { resolve(body as Upload); return; }
      const msg = (body as { error?: { message?: string } } | null)?.error?.message;
      reject(new Error(msg ? msg.charAt(0).toUpperCase() + msg.slice(1).replace(/([^.!?])$/, '$1.') : `The upload of ${file.name} did not finish. Try again.`));
    });
    xhr.addEventListener('error', () => reject(new Error(`The upload of ${file.name} did not reach the server. Check that FormSocial is running.`)));
    const fd = new FormData();
    fd.append('file', file, file.name);
    xhr.send(fd);
  });
}

export function filesFrom(e: DragEvent): File[] {
  return Array.from(e.dataTransfer?.files ?? []).filter((f) => /^(video|image)\//.test(f.type) || /\.(mp4|mov|m4v|webm|png|jpe?g|webp|gif)$/i.test(f.name));
}

export function dropZone(zone: HTMLElement, onFiles: (files: File[]) => void): void {
  let depth = 0;
  const has = (e: DragEvent): boolean => !!e.dataTransfer?.types.includes('Files');
  zone.addEventListener('dragenter', (e) => { if (!has(e)) return; e.preventDefault(); depth += 1; zone.classList.add('is-drag-over'); });
  zone.addEventListener('dragover', (e) => { if (has(e)) e.preventDefault(); });
  zone.addEventListener('dragleave', () => { depth = Math.max(0, depth - 1); if (!depth) zone.classList.remove('is-drag-over'); });
  zone.addEventListener('drop', (e) => {
    if (!has(e)) return;
    e.preventDefault();
    depth = 0;
    zone.classList.remove('is-drag-over');
    const files = filesFrom(e);
    if (files.length) onFiles(files);
  });
}
