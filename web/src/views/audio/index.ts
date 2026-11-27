import type { View } from "../registry";
import { placeholder } from "../../ui/placeholder";

export const view: View = {
  id: "audio",
  title: "Audio",
  icon: "audio",
  mount(root) {
    placeholder(root, "Audio", "Voices, takes, sound effects, music and the mix arrive with the next version.", "web/src/views/audio/");
  },
};
