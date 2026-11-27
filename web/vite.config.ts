import { defineConfig, type Plugin } from "vite";
import { writeFileSync } from "node:fs";
import { resolve } from "node:path";

const FRONTEND_PORT = 5760;
const BACKEND = "http://127.0.0.1:8760";

const toBackend = {
  target: BACKEND,
  changeOrigin: true,
  configure: (proxy: { on(event: "proxyReq", fn: (req: { getHeader(name: string): unknown; setHeader(name: string, value: string): void }) => void): void }) => {
    proxy.on("proxyReq", (req) => {
      if (req.getHeader("origin")) req.setHeader("origin", BACKEND);
    });
  },
};

const keepDistPlaceholder: Plugin = {
  name: "formsocial-keep-dist-placeholder",
  apply: "build",
  closeBundle() {
    writeFileSync(resolve(import.meta.dirname, "dist/.gitkeep"), "");
  },
};

export default defineConfig({
  plugins: [keepDistPlaceholder],
  server: {
    host: false,
    port: FRONTEND_PORT,
    strictPort: true,
    proxy: {
      "/api": toBackend,
      "/mcp": toBackend,
      "/healthz": toBackend,
    },
  },
  preview: { host: false, port: FRONTEND_PORT, strictPort: true },
  build: { outDir: "dist", emptyOutDir: true, target: "es2022", sourcemap: false },
});
