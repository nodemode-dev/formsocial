import "./ui/frame/index.css";
import "./styles/dock-tokens.css";
import { startApp } from "./ui/frame/frame";
import { mountDock } from "./dock-adapter";
import { VIEWS } from "./views/registry";

const root = document.getElementById("app");
if (root) void startApp(root, VIEWS, { mountDock });
