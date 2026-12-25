# Changelog

Every release of FormSocial, newest first. Each section is the release notes formcompiler publishes: what changed for the person using the app, then what changed for developers. Earlier versions are in `.docs/wiki/Releases.md`.

## 0.10.2

A release of fixes for publishing, importing, review and the library.

### Changed

- API tokens can publish only when Settings, Agents is set to **Allowed**. Scripts that publish with a token are refused until you choose it.
- If someone other than the owner changes an approved or scheduled post's texts, title, caption, clip or pictures, or starts a new render, the post goes back to review. The same holds for a published post that still has texts to send. With publishing for members turned off, members cannot approve or schedule.
- A scheduled post more than a day overdue is not published. The window lists such posts, with **Publish now** and **Reschedule**.
- Saving account sign-in details replaces everything kept for that account, so enter every value and press Connect again where the platform has it.
- FormSocial asks which account to use when only one of several can post.
- After the update FormSocial lists once any posts that may hold another post's clip, and can put the right one back.

### Fixed

- One platform text is published once, even from two windows, and a post the platform already shows as published is recorded that way.
- A post or render cut off by closing the app or cancelling can be tried again.
- When the connection drops or a platform fails just as a post is being sent, FormSocial does not try again by itself. It names the platform to look at, and asks before a retry from the window.
- **Check** does not publish a copy Instagram or Threads prepared if the text changed or the post went back to review since.
- Changing a caption's first line renames the imported post instead of making a second one.
- Importing a post kit or posts folder again keeps your edits and what was really published, and each post gets its own clip.
- Scheduled posts publish on time however many are waiting, text posts too, and taking a post off the schedule no longer publishes it.
- X no longer counts file names and version numbers as links, adds a link twice, or fails when two texts post at once.
- Files still open after the data folder is moved or restored, and the library serves them only as video, picture or sound.
- A video or sound opened in its own tab plays.
- The agent panel recovers from dropped connections and failed installs. In a zoomed browser tab, menus open where you click and Settings drags with the pointer.
- Right-clicking selected text offers the system menu, so you can copy it.
- Shell tabs in the installed Linux app use your own libraries and search path, and removing the applications menu entry says so when it fails.
- Settings you change stay after a reload. On Android a shared file is imported once, a waiting save survives the app being restored, and a server that failed to start is tried again.

## 0.10.1

A small fix release.

### Fixed

- Right-clicking the window no longer opens the browser's menu (Back, Refresh, Save as, Print). Text fields and the terminal keep Cut, Copy and Paste.

## 0.10.0

FormSocial's window now works the way the other FormAI apps do, and an agent program can start its MCP server with one command.

### New

- Settings, Agents: **Show agent dock tour again**. The short tour of the agent dock now shows by itself only the first time the dock opens. Skip, or closing the dock half way, ends it for good.
- Menu bar on Windows and Linux: press Alt to move to it, Alt and a menu's first letter or F10 to open one, and type the first letters of a row to jump to it.
- Settings can be moved by its title and opens where you left it. In a narrow window its sections stay beside it as icons.
- Agents: `formsocial run mcp` starts the MCP server for programs that only start local commands, and `formsocial run mcp --check` says in one line whether it is there. `formsocial mcp` still works.

### Improved

- Menus: a long menu stops at three quarters of the window and scrolls, with a small arrow while there is more below. Menus no longer cover the menu bar.
- Side panel: the arrow at its edge is always there, dragging it far to the left hides it, and a double-click on the edge brings back its usual width.
- Settings: the gear is the same one as in the other FormAI apps.
- Keys: Settings shows the last four characters of a saved ElevenLabs or provider key. Opening FormSocial or its settings no longer reads your keys from the system keychain; a key is read only when something uses it.
- Splash: the bar now fills in the time the splash is on screen.

### Fixed

- The MCP server over stdio stopped at once when no token was set or the server was not running. It now starts and lists its tools, and says what is missing when a tool is called.
- The theme, the panel sizes and the tour choice are kept when FormSocial has to start on another port.

## 0.9.1

A small fix release.

### Fixed

- The Android app builds with FFmpeg inside it, so mixing audio and rendering video work on a phone or tablet. It uses FFmpeg release 7.1.5-3, which has an Android build, and every file is checked before it is packed.

## 0.9.0

FormSocial comes to Android, the dock's chat can answer through a provider you choose, and Windows and Linux get FormSocial's own titlebar.

### New

- Android: FormSocial for Android 14 or newer on arm64, the same server and window as the desktop app, with desktop, tablet and phone layouts. The server runs inside the app, on the device.
- Android: share videos and pictures from another app into FormSocial to start a post. Exports, rendered videos, subtitles and review files are saved through Android's save sheet.
- Android: Connect for X and YouTube signs in through a Custom Tab and finishes when you come back to FormSocial; every other platform takes pasted details.
- Assistant: the dock's chat can answer through a language model provider you choose, working with FormSocial's own tools. It is off until you turn it on in Settings, Agents, Assistant and providers. The presets are OpenCode, OpenCode Go, Anthropic, OpenAI, xAI, Google, OpenRouter, Ollama and LM Studio, or add your own provider with its address, model and key.
- Agents: OpenCode is in the dock and the Install menu, with FormSocial's tools. On Android the dock lists Ollama by its address and the agents Termux reports.
- Windows and Linux: FormSocial draws its own titlebar with the menus, the title and the window buttons. On Linux, Settings, General, Titlebar, "Use the desktop's titlebar" lets the desktop draw it instead, with the menus in a row under it.

### Improved

- Keys: account tokens, sign-in secrets, webhook secrets and the ElevenLabs key are kept in the system keychain, or, when there is none, in an encrypted file whose key lives in your config folder, never beside it. On Android they are sealed with a key held by the Android Keystore. `formsocial where` says which.
- Connect: a sign-in that comes back to a browser without your FormSocial session waits for you to return to the window, so X and YouTube also sign in from the desktop app's own browser.
- macOS: every menu is in the Mac's menu bar, built from the same command list as the shortcuts and the command palette, and none is drawn in the window.

### Changed

- Agents: Grok is now named Grok Build, xAI's name for it. Cursor and Antigravity are found under either of their program names.
- Keys: at the first start of 0.9.0 the keys kept in the database move into the key store, and the old `secret.key` in the data folder is removed once every key has moved.

### Known issues

- Android: mixing and rendering need FFmpeg from formai-binaries' Android release. A build made without it says plainly that mixing and rendering are not in it; writing, voice-over, review and publishing work.
- Android: terminals do not run inside the app. Claude Code, Codex, OpenCode and Grok Build start in Termux once FormSocial may run commands there.

### Under the hood

- `internal/formsecrets` is the family's key store in Go and `internal/providers` the providers setting; the shared dock module is 2.4.0; `setup/build_android` builds the APK.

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
