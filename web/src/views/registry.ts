import type { View } from "../ui/frame/api";
export type { View, ViewContext } from "../ui/frame/api";

import { view as posts } from "./posts/index";
import { view as audio } from "./audio/index";
import { view as review } from "./review/index";
import { view as publish } from "./publish/index";
import { view as graph } from "./graph/index";

export const VIEWS: View[] = [posts, audio, review, publish, graph];
