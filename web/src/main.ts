import "./ui/theme/tokens.css";
import "./ui/theme/z-layers.css";
import "./ui/base.css";
import { signIn } from "./ui/gate";
import { startShell } from "./ui/shell";

const root = document.getElementById("app");

if (root) {
  signIn(root)
    .then((user) => startShell(root, user))
    .catch(() => {
      root.textContent = "FormSocial could not reach its server. Start it with ./formsocial and reload.";
    });
}
