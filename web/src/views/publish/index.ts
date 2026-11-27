import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "publish",
  title: "Publish",
  icon: "publish",
  mount(root) {
    placeholder(root, "Publish", "Platform accounts and publishing arrive with version 0.3.0.", "web/src/views/publish/");
  },
};
