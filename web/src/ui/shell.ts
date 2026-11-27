import { api } from "../api/client";
import { ROUTES, type Principal } from "../api/types";
import { VIEWS, type View, type ViewContext } from "../views/registry";
import { el, setAttr, setText, show } from "./dom";
import { icon } from "./icons";

interface Slot { view: View; root: HTMLElement; button: HTMLButtonElement; mounted: boolean }

export function startShell(root: HTMLElement, user: Principal): void {
  const shell = el("div", "shell");
  const rail = el("nav", "rail", undefined, { "aria-label": "Sections" });
  const brand = el("div", "brand");
  brand.append(icon("mark"), el("span", "", "FormSocial"));
  rail.append(brand);

  const top = el("header", "topbar");
  const heading = el("h1", "", "");
  const status = el("div", "topbar-status", "", { "aria-live": "polite" });
  top.append(heading, status);

  const main = el("main", "main");
  const dock = el("div", "dock-slot", undefined, { id: "dock-slot" });

  const slots = new Map<string, Slot>();
  let current: Slot | null = null;

  const ctx: ViewContext = {
    user,
    setStatus: (text) => setText(status, text),
    go: (id, rest = "") => {
      location.hash = rest ? `#/${id}/${rest}` : `#/${id}`;
    },
  };

  for (const view of VIEWS) {
    const button = el("button", "rail-item", undefined, { type: "button", title: view.title });
    button.append(icon(view.icon), el("span", "", view.title));
    button.addEventListener("click", () => ctx.go(view.id));
    rail.append(button);
    const section = el("section", "view", undefined, { id: "view-" + view.id, "aria-label": view.title });
    section.hidden = true;
    main.append(section);
    slots.set(view.id, { view, root: section, button, mounted: false });
  }

  const foot = el("div", "rail-foot");
  const who = el("div", "rail-user", user.name);
  const out = el("button", "rail-item", undefined, { type: "button", title: "Sign out" });
  out.append(icon("out"), el("span", "", "Sign out"));
  out.addEventListener("click", () => {
    void api.post(ROUTES.auth + "/logout").finally(() => location.reload());
  });
  foot.append(who, out);
  rail.append(foot);

  shell.append(rail, top, main, dock);
  root.append(shell);

  function route(): void {
    const parts = location.hash.replace(/^#\/?/, "").split("/");
    const id = parts[0] ?? "";
    const rest = parts.slice(1).join("/");
    const next = slots.get(id) ?? slots.get(VIEWS[0]!.id)!;
    if (current !== next) {
      if (current) {
        current.view.hide?.();
        show(current.root, false);
        setAttr(current.button, "aria-current", null);
      }
      if (!next.mounted) {
        next.view.mount(next.root, ctx);
        next.mounted = true;
      }
      show(next.root, true);
      setAttr(next.button, "aria-current", "page");
      setText(heading, next.view.title);
      setText(status, "");
      current = next;
    }
    next.view.show?.(rest);
  }

  window.addEventListener("hashchange", route);
  route();
}
