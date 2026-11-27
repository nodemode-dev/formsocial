import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "posts",
  title: "Posts",
  icon: "posts",
  mount(root) {
    placeholder(root, "Posts", "The post library and editor arrive with the next version.", "web/src/views/posts/");
  },
};
