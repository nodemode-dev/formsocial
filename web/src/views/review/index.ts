import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "review",
  title: "Review",
  icon: "review",
  mount(root) {
    placeholder(root, "Review", "The review queue, comments and the voice-over review page arrive with the next version.", "web/src/views/review/");
  },
};
