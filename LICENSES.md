# Licences · formsocial

FormSocial is GPL-3.0-only (LICENSE, NOTICE). Everything it carries must be compatible with GPL-3.0. Nothing is added to the tree before it is entered here.

## Server (Go)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| modernc.org/sqlite | 1.60.1 | BSD-3-Clause | internal/store, the database driver |
| modernc.org/libc, mathutil, memory | as in go.sum | BSD-3-Clause | brought by the driver |
| github.com/dustin/go-humanize | 1.0.1 | MIT | brought by the driver |
| github.com/google/uuid | 1.6.0 | BSD-3-Clause | brought by the driver |
| github.com/mattn/go-isatty | 0.0.24 | MIT | brought by the driver |
| github.com/ncruces/go-strftime | 1.0.0 | MIT | brought by the driver |
| github.com/remyoudompheng/bigfft | as in go.sum | BSD-3-Clause | brought by the driver |
| golang.org/x/sys | 0.48.0 | BSD-3-Clause | brought by the driver |
| github.com/creack/pty | 1.1.24 | MIT | internal/agentrun, the dock's terminals |
| github.com/coder/websocket | 1.8.15 | ISC | internal/agentrun, terminal and chat streams |

## Web client (build tools only, nothing shipped to the browser from them)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| vite | ^8.3.3 | MIT | web, the build |
| typescript | ^7.0.2 | Apache-2.0 | web, the type check |
| @types/node | ^22.20.5 | MIT | web, types for the build config |

## Web client (shipped to the browser)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| @xterm/xterm | 6.0.0 | MIT | the dock's terminals |
| @xterm/addon-fit | 0.11.0 | MIT | the dock's terminals |

## Programs FormSocial calls but does not ship

| Program | Licence | Note |
| --- | --- | --- |
| ffmpeg, ffprobe | LGPL or GPL, by the build the person installs | Found on PATH or through FORMSOCIAL_FFMPEG and FORMSOCIAL_FFPROBE. A separate program, never bundled. |

## Carried from the Form family (all Copyright NodeAgentc, Inc.)

Apache-2.0 work carried into this GPL-3.0-only repository keeps its notices. The Apache-2.0 text is at `web/src/ui/kit/LICENSE-formvis.txt`.

### Copied unchanged

| File here | Source | Licence |
| --- | --- | --- |
| `web/src/ui/kit/tokens.css`, `scrollbars.css`, `dom.ts`, `theme-boot.js` | formvis 1.53.9, by way of the family design pack | Apache-2.0 (parts MIT, from the NodeMode base) |
| `web/src/ui/kit/commands.ts` | FormDeck `frontend/src/ui/commands.ts` | Apache-2.0 |
| `web/src/dock/` (16 files, module 2.2.1, hashes in its `MANIFEST.json`) | Form.md `web/src/dock/` (itself an unchanged copy of the FormVis dock) | Apache-2.0 |
| `web/src/fonts/inter-*.woff2` with `Inter-OFL.txt` | Form.md `web/src/fonts/` | SIL OFL 1.1 |
| `web/src/fonts/jetbrains-mono-*.woff2` with `JetBrainsMono-OFL.txt` | Form.md `web/src/fonts/` | SIL OFL 1.1 |

### Copied and changed

| File here | Source | What changed |
| --- | --- | --- |
| `web/src/ui/kit/themes.ts` | formvis `themes.ts` | two guards for stricter TypeScript settings (lines 84 and 87) |
| `web/src/ui/kit/dropdown.ts` | FormDeck `frontend/src/ui/dropdown.ts` | class prefix `fs-`, `aria-expanded`, Tab closes the pop, one guard |
| `web/src/ui/kit/toast.ts` | FormDeck `frontend/src/ui/toast.ts` | class prefix `fs-`, an exported kind type, error toasts use the alert role |
| `internal/mcp/server.go`, `tools.go`, `bridge.go` | Form.md `internal/mcp/server.go`, `tools.go`, `cmd/form-md/bridge.go` | renamed for FormSocial, FormSocial's auth and outside-agent rule, its own tools |
| `internal/agentlookup/` | Form.md `internal/agentlookup/` | Ollama added as a fifth kind, desktop-only parts left out |
| `internal/agentrun/`, `internal/dockapi/` | Form.md `internal/claudecode/` | renamed, the Ollama tool loop and the loopback guard added |
| `web/src/dock-adapter.ts`, `web/src/styles/dock-tokens.css` | Form.md's files of the same names | FormSocial's kinds and token names |
| `.mcp.json`, `.cursor/mcp.json`, `.claude/settings.json`, `examples/agents/` | Form.md's files of the same names | server name, variables and port |

### Written here from family recipes

`web/src/ui/kit/` (menu, dialogs, tabs, icons, brand mark, the control, overlay, panel and light sheets) and `web/src/ui/frame/` are new code that follows the measured recipes of FormDeck and formvis (Apache-2.0) and FormPortal (GPL-3.0-only): same values and structure, `fs-` class prefix.

## Patterns followed, with no file copied

- nodemode-dev/form.md (Apache-2.0): the module seam, the settings table, numbered embedded migrations, the embedded web client, the Vite proxy with the Origin rewrite. Written fresh here.
- nodemode-dev/formcut (Apache-2.0): ducking music under the voice, one measured loudness gain, the `.fmc` project file shape. Written fresh in Go.
