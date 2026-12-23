import { bootScale, syncScale } from "./ui/kit/ui-scale";
import { hideBrowserMenu } from "./ui/kit/browser-menu";
import "./ui/frame/index.css";
import "./styles/dock-tokens.css";
import { startApp } from "./ui/frame/frame";
import { mountDock } from "./dock-adapter";
import { VIEWS } from "./views/registry";

hideBrowserMenu();
bootScale();
void syncScale();
const root = document.getElementById("app");
if (root) void startApp(root, VIEWS, { mountDock });
