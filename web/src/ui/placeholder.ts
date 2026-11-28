import { el } from "./dom";

export function placeholder(root: HTMLElement, title: string, body: string, owner: string): void {
  const box = el("div", "fs-empty");
  box.append(el("span", "fs-empty-title", title), el("span", "fs-empty-note", body), el("code", "fs-note", owner));
  root.append(box);
}
