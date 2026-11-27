import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "settings",
  title: "Settings",
  icon: "settings",
  mount(root) {
    placeholder(root, "Settings", "The ElevenLabs key, accounts and people arrive with the next version.", "web/src/views/settings/");
  },
};
