import { setClass, setHidden } from '../../ui/kit/dom';
import { icon } from '../../ui/kit/icons';

type Stopper = () => void;

let current: { key: string; stop: Stopper } | null = null;
const listeners = new Set<(key: string | null) => void>();
const audio = new Audio();
audio.preload = 'none';

const tell = (): void => { for (const fn of listeners) fn(current?.key ?? null); };

export function claim(key: string, stop: Stopper): void {
  if (current && current.key !== key) { const old = current; current = null; old.stop(); }
  current = { key, stop };
  tell();
}

export function release(key: string): void {
  if (current?.key !== key) return;
  current = null;
  tell();
}

export function stopAll(): void {
  const old = current;
  current = null;
  old?.stop();
  tell();
}

export const playing = (): string | null => current?.key ?? null;

export function onPlaying(fn: (key: string | null) => void): void { listeners.add(fn); }

export function toggle(key: string, url: string, onError?: (text: string) => void): void {
  if (current?.key === key) { stopAll(); return; }
  claim(key, () => { audio.pause(); audio.removeAttribute('src'); audio.load(); });
  audio.src = url;
  audio.onended = () => release(key);
  audio.onerror = () => { release(key); onError?.('That sound could not be played. Try again.'); };
  audio.play().catch(() => { release(key); onError?.('That sound could not be played. Try again.'); });
}

export function guardMedia(m: HTMLMediaElement, key: string): void {
  m.addEventListener('play', () => claim(key, () => m.pause()));
  m.addEventListener('pause', () => release(key));
  m.addEventListener('ended', () => release(key));
}

export const playIcons = (size: number): string => `<span class="fs-audio-ic" data-i="play">${icon('play', size)}</span><span class="fs-audio-ic" data-i="stop" hidden>${icon('stop', size)}</span>`;

export function setPlayIcon(btn: HTMLElement, on: boolean): void {
  setClass(btn, 'is-active', on);
  const a = btn.querySelector<HTMLElement>('[data-i="play"]');
  const b = btn.querySelector<HTMLElement>('[data-i="stop"]');
  if (a) setHidden(a, on);
  if (b) setHidden(b, !on);
}
