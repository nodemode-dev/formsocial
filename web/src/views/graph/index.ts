import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "graph",
  title: "Recipes",
  icon: "graph",
  mount(root) {
    placeholder(root, "Recipes", "The webhook graph and its ready-made recipes arrive with version 0.3.0.", "web/src/views/graph/");
  },
};
