import { el } from "./dom";

export function placeholder(root: HTMLElement, title: string, body: string, owner: string): void {
  const box = el("div", "empty");
  box.append(el("h2", "", title), el("p", "", body), el("p", "", ""));
  (box.lastElementChild as HTMLElement).append(el("code", "", owner));
  root.append(box);
}
