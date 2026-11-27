import type { IconName } from "../ui/icons";
import type { Principal } from "../api/types";

export interface ViewContext {
  user: Principal;
  setStatus(text: string): void;
  go(viewId: string, rest?: string): void;
}

export interface View {
  id: string;
  title: string;
  icon: IconName;
  mount(root: HTMLElement, ctx: ViewContext): void;
  show?(rest: string): void;
  hide?(): void;
}

import { view as posts } from "./posts/index";
import { view as audio } from "./audio/index";
import { view as review } from "./review/index";
import { view as publish } from "./publish/index";
import { view as graph } from "./graph/index";
import { view as settings } from "./settings/index";

export const VIEWS: View[] = [posts, audio, review, publish, graph, settings];
