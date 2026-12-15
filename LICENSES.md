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
| golang.org/x/sys | 0.48.0 | BSD-3-Clause | brought by the driver; also internal/agentrun on Windows, the dock's terminals through ConPTY |
| github.com/creack/pty | 1.1.24 | MIT | internal/agentrun on macOS and Linux, the dock's terminals |
| github.com/coder/websocket | 1.8.15 | ISC | internal/agentrun, terminal and chat streams |
| github.com/zalando/go-keyring | 0.2.9 | MIT | internal/formsecrets, the system keychain |
| github.com/godbus/dbus/v5 | 5.2.2 | BSD-2-Clause | brought by go-keyring, the Linux Secret Service |
| github.com/danieljoos/wincred | 1.2.3 | MIT | brought by go-keyring, the Windows Credential Manager |

## Web client (build tools only, nothing shipped to the browser from them)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| vite | ^8.3.3 | MIT | web, the build |
| typescript | ^7.0.2 | Apache-2.0 | web, the type check |
| @types/node | ^22.20.5 | MIT | web, types for the build config |
| @tauri-apps/cli | 2.13.0 | Apache-2.0 or MIT | builds the desktop app |

## Desktop app (src-tauri, shipped inside FormSocial.app)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| tauri, tauri-build | 2.13.0, as in Cargo.lock | Apache-2.0 or MIT | the window, the splash, the menu bar |
| tauri-plugin-shell, -dialog, -opener, -single-instance | 2.x, as in Cargo.lock | Apache-2.0 or MIT | starting the server, the pickers, opening links, one copy at a time |
| objc2, objc2-app-kit | 0.6, 0.3 | MIT | macOS only: the hidden window until ready, the round splash |
| the other crates in src-tauri/Cargo.lock | as listed there | MIT, Apache-2.0, BSD, ISC, Zlib, Unicode-3.0, Unlicense or CC0 (most offer a choice) | brought by Tauri |
| cssparser, cssparser-macros, selectors, dtoa-short, option-ext | as in Cargo.lock | MPL-2.0 | brought by Tauri; used unmodified, so MPL-2.0 asks only that their source stays available, which crates.io does |
| WebKitGTK | the system's | LGPL-2.1 | Linux only, loaded from the system, not shipped; macOS uses the system's WebKit |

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
| `web/src/ui/kit/tokens.css`, `scrollbars.css`, `dom.ts` | formvis 1.53.9, by way of the family design pack | Apache-2.0 (parts MIT, from the NodeMode base) |
| `web/src/ui/kit/commands.ts` | FormDeck `frontend/src/ui/commands.ts` | Apache-2.0 |
| `web/src/dock/` (16 files, module 2.3.1, hashes in its `MANIFEST.json`) | Form.md `web/src/dock/` (itself an unchanged copy of the FormVis dock) | Apache-2.0 |
| `src-tauri/src/desktop_entry.rs`, `src-tauri/src/ui_scale.rs`, `web/src/ui/kit/ui-scale.ts` | the Form family modules (FormAI suite, 0.7.0 here) | Apache-2.0 |
| `web/src/fonts/inter-*.woff2` with `Inter-OFL.txt` | Form.md `web/src/fonts/` | SIL OFL 1.1 |
| `web/src/fonts/jetbrains-mono-*.woff2` with `JetBrainsMono-OFL.txt` | Form.md `web/src/fonts/` | SIL OFL 1.1 |

### Copied and changed

| File here | Source | What changed |
| --- | --- | --- |
| `web/src/ui/kit/themes.ts` | formvis `themes.ts`, with the theme table and `accentInk` of the family set | two guards for stricter TypeScript settings; FormSocial's defaults; the ink goes to `--text-on-accent` |
| `web/src/ui/kit/theme-boot.js` | formvis 1.53.9, by way of the family design pack | the 26 family profiles, FormSocial's defaults, the ink on the accent and the true black mark |
| `src-tauri/src/system_wayland.rs` | FormVis 2.10.1 `src-tauri/src/system_wayland.rs` | the opt-out is `FORMSOCIAL_BUNDLED_WAYLAND` and the message names formsocial |
| `src-tauri/windows/hooks.nsh` | formpdf `src-tauri/windows/hooks.nsh` | the engine's name, `formsocial-server.exe` |
| `web/src/ui/kit/dropdown.ts` | FormDeck `frontend/src/ui/dropdown.ts` | class prefix `fs-`, `aria-expanded`, Tab closes the pop, one guard |
| `web/src/ui/kit/toast.ts` | FormDeck `frontend/src/ui/toast.ts` | class prefix `fs-`, an exported kind type, error toasts use the alert role |
| `internal/mcp/server.go`, `tools.go`, `bridge.go` | Form.md `internal/mcp/server.go`, `tools.go`, `cmd/form-md/bridge.go` | renamed for FormSocial, FormSocial's auth and outside-agent rule, its own tools |
| `internal/agentlookup/` | Form.md `internal/agentlookup/` | brought to the family finder 1.2.0 (Grok Build, the install argv, the cmd.exe check and short names), Ollama added as a further kind, desktop-only parts left out |
| `internal/agentrun/`, `internal/dockapi/` | Form.md `internal/claudecode/` | renamed, the Ollama tool loop and the loopback guard added |
| `web/src/dock-adapter.ts`, `web/src/styles/dock-tokens.css` | Form.md's files of the same names | FormSocial's kinds and token names |
| `.mcp.json`, `.cursor/mcp.json`, `.claude/settings.json`, `examples/agents/` | Form.md's files of the same names | server name, variables and port |
| `src-tauri/src/main.rs`, `engine_start.rs`, `reveal.rs`, `menu.rs`, `src-tauri/splash/index.html`, `tools/build_desktop`, `build_app` | Form.md's files of the same names | FormSocial's names, data folder and port; the login PATH for the server; the folder and file pickers; FormSocial's menus; Windows job object and tests left out |
| `internal/auth/desktop.go` | Form.md `internal/auth/desktop.go` | FormSocial's users table, the owner named after the Mac's user, the window lands on Home |
| `internal/formsecrets/`, `internal/userfile/` | FormNET 0.13.0 `internal/formsecrets/`, `internal/userfile/` (Apache-2.0), the Go form of the family's `form_secrets.py` | module path, comments taken out, the Windows file check left out |
| `internal/providers/` | FormNET 0.13.0 `internal/providers/` (Apache-2.0) | settings kept in FormSocial's settings table, keys through `contract.Secrets`, the instructions passed in, token counts read |
| `src-tauri/src/titlebar.rs`, `web/src/ui/frame/caption.ts`, `web/src/dock-tabs.ts`, `web/src/android.ts` | FormNET 0.13.0's files of similar names (Apache-2.0) | FormSocial's names, classes and bridge |
| `android/` | FormNET 0.13.0 `android/` (Apache-2.0), itself after FormPDF's shell | FormSocial's names, port, shared media files, Custom Tab sign-in and the save sheet; `SecretKey.kt`, `Termux.kt`, `EngineProvider.kt` are the family's shared files, only the package line changed |
| `web/src/dock/` 2.4.0 | the family dock module, byte for byte as in FormNET and Form.md | nothing |
| AndroidX browser 1.8.0 | Apache-2.0 | the Android shell, Custom Tabs for sign-in |

### Written here from family recipes

`web/src/ui/kit/` (menu, dialogs, tabs, icons, the control, overlay, panel and light sheets) and `web/src/ui/frame/` are new code that follows the measured recipes of FormDeck and formvis (Apache-2.0) and FormPortal (GPL-3.0-only): same values and structure, `fs-` class prefix.

### The icon

The FormSocial icon is the owners' own art, from 0.4.1: the six 1024 px originals in `assets/app-icon/source/`, and every size made from `formsocial_icon_dark.png` with Pillow (Lanczos) in `src-tauri/icons/`, `src-tauri/splash/icon.png`, `web/public/favicon.png`, `web/public/brand/formsocial-icon.png` (the window's mark, which `web/src/ui/kit/brand.ts` names) and `assets/app-icon/formsocial-256.png`. It replaces the hand-drawn SVG mark of 0.4.0.

## Patterns followed, with no file copied

- nodemode-dev/form.md (Apache-2.0): the module seam, the settings table, numbered embedded migrations, the embedded web client, the Vite proxy with the Origin rewrite. Written fresh here.
- nodemode-dev/formcut (Apache-2.0): ducking music under the voice, one measured loudness gain, the `.fmc` project file shape. Written fresh in Go.
