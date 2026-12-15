# Changelog

Every release of FormSocial, newest first. Each section is the release notes formcompiler publishes: what changed for the person using the app, then what changed for developers. Earlier versions are in `.docs/wiki/Releases.md`.

## 0.8.0

Terminals and agent programs on Windows, and a title bar that fits a narrow window.

For the person using it:

- Windows: the agent dock's terminals work, with the shell tab, Claude Code, Codex, Cursor, Antigravity and Grok Build tabs, the Install buttons and the Claude Code chat. They run in the Windows pseudo console (ConPTY), which needs Windows 10 version 1809 or later.
- In a narrow window, or at a larger interface size, the title bar folds Undo, Redo, Find a Command, Chat, Terminal and Settings into a More tools button, and at the narrowest also Request review and the other ways to publish, so Publish and your account button always stay in the window.

Fixed:

- At about 960 px wide (1440 px at 150%) Request review, Publish and the account button ran past the window's edge and were cut off.
- A first prompt waiting for a Claude Code tab on Windows could be typed while the program was still printing, once the tab's scrollback was full.

For developers:

- `internal/agentrun` starts a tab's program behind a small `console` interface: creack/pty on macOS and Linux as before, ConPTY through `golang.org/x/sys/windows` on Windows (`console_windows.go`). `Gate` no longer refuses Windows.
- The title bar's steps are `@container fs-app` queries on `.fs-app`, so they follow the interface size in a browser too.

## 0.7.0

The Form suite release: Grok Build in the dock, Install buttons, a safer Chat, an interface size and the family themes.

For the person using it:

- Security: Chat now sends your message to Claude Code on standard input instead of its command line, and any program started through a Windows .cmd or .bat is checked first, so text with & or other special characters can never start another program.
- Grok Build (xAI's grok program) is the fifth agent program in the dock, with its own tab and FormSocial's tools.
- A missing agent program has an Install button in the dock and in the Agents menu: one click runs the maker's installer in a dock tab, and the program opens when it is done.
- Settings, Appearance, Interface size: 75 to 150%, or any value from 50 to 200%, also from the View menu and with Ctrl or Cmd and plus, minus or 0. It is kept between starts.
- 26 themes, six of them light, with FORM-DARK and AMOLED Black in true black. New users start on FORM-DARK with the FormSocial blue accent; your saved theme and accent stay as you chose them, and you can switch at any time. Text on the accent colour is black or white, whichever reads.
- The side panel starts with the FormSocial icon, name and "by nodemode.ai".
- Linux AppImage: it adds itself to your applications menu on first start, with a notice offering Remove and a setting to turn it off.

Changed:

- The server now listens on 8790, was 8760, so FormSocial and FormNET can run at the same time. The development client stays on 5760. The desktop app moves by itself.
- Agent setups made before 0.7.0 still point at 8760. `formsocial agents install` keeps an entry it finds and does not rewrite it, so remove the `formsocial` entry from each agent program's settings (Claude Code's `~/.claude.json`, Codex's `~/.codex/config.toml`, Cursor's `~/.cursor/mcp.json`, Antigravity's `~/.gemini/config/mcp_config.json`) and run `formsocial agents install` again, or set `FORMSOCIAL_MCP_URL=http://127.0.0.1:8790` where you start the agent.

Fixed:

- Linux AppImage no longer crashes at start on Wayland desktops; it uses the system's Wayland libraries when present; FORMSOCIAL_BUNDLED_WAYLAND=1 keeps the AppImage's own copies; deb, rpm and Flatpak are not affected.
- The Windows installer stops a running FormSocial server before it replaces the files.
- A prompt with several lines sent to a running Claude Code tab arrives whole.
- The Mac menu's Zoom items now change the same saved size as Settings.

For developers:

- `internal/agentlookup` follows the family finder 1.2.0: Grok Build, Cursor's Windows installer, `InstallArgv`, the cmd.exe refusal check, npm shim resolution and the short-name retry; `StartArgv` and `Run` return an error.
- The shared dock is module 2.3.0; the engine reports contract 2.3.0 and `POST /api/agents/install`.
- Windows routes for every program: the note in a file (`--append-system-prompt-file`), short names and copies beside the working folder, a refused first prompt typed when the tab is ready, Codex's `-c` values bare when quoting would be refused; the shell tab is PowerShell or COMSPEC there.
- New desktop modules `system_wayland.rs`, `desktop_entry.rs`, `ui_scale.rs` and `src-tauri/windows/hooks.nsh`; `HASHOUT_LOG.md` records why.

## 0.6.0

FormSocial for Windows.

For the person using it:

- FormSocial installs on Windows 10 and 11 with its own installer, or runs from a portable zip without installing. The server runs inside the app and keeps your data in the FormSocial folder in your user folder, as on a Mac.
- On Windows the agent dock's terminals and agent programs are off, with a sentence saying so; its Ollama chat works. Everything else is the same as on macOS and Linux.

For developers:

- `./build_app` runs in Git Bash on Windows: it compiles `bin/formsocial.exe`, and `tools/build_desktop` names the sidecar `formsocial-server-<triple>.exe`, asks Rust for the MSVC toolchain and bundles an NSIS installer.
- The desktop shell passes the computer's PATH to the server unchanged on Windows; splitting it on ':' as on macOS and Linux would have broken it.
- formcompiler builds `windows-x64` with the portable zip on.

## 0.5.1

The README and the community files for a released app. Nothing in the app changed.

For developers:

- The README has the Form family layout: the icon for dark and light, the release badge, Download through formai.tools for macOS and Linux, a hero and four features with dark and light screens, and the family's sections through Maintainers and License.
- CODE_OF_CONDUCT.md, CONTRIBUTING.md (what CI runs, the folders, the rules) and SECURITY.md (supported versions, the routes open without a sign-in, how secrets, publishing, agents, webhooks and files are kept), and `.github/CODEOWNERS` naming both owners.

## 0.5.0

FormSocial's first public release: social posts for your own accounts, with the owners' icon.

For the person using it:

- Nothing is built in for any brand. Each platform card shows the account you connect and nothing before it; the setup steps for Instagram, Threads and TikTok no longer name another company's accounts.
- Reddit posts only to the subreddit you set on the account. Without one, a publish (a dry run too) stops and says to set it, instead of going to a default.
- The pronunciation rules start empty; add your own brand names in Audio, Brand pronunciation.
- An X post kit takes each text's link from its app's `url` in the kit; an app without one gets a warning in the import report and no link.
- FormSocial has its final icon, a paper plane drawn as a pink to violet ribbon, in the app, the window, the splash and the favicon.

For developers:

- `build_app` and `tools/build_desktop` take `--config FILE` and pass it to `tauri build`, so formcompiler builds FormSocial for macOS and Linux x64; `.github/workflows/ci.yml` runs the TypeScript check, the web build, gofmt, go vet and a version check.
- The `formsocial-harness` sub-skill `import-formai` is now `import-posts`, for a person's own posts folder, scripts and post kit; the agent manifest and `internal/agentkit/manifest.go` follow.
- The docs, the agent dock's note and the MCP server's instructions describe a self-hosted app for one person or a small team.
