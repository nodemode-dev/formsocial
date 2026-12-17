# The desktop app

FormSocial.app is the whole of FormSocial in one Mac app: the server runs inside it, the window opens signed in, and your data stays in `~/FormSocial`. It is built the same way as Form.md: a small Tauri shell around the FormSocial server.

## Build it

Needs Go 1.26 or newer, Node 22 or newer, the Xcode Command Line Tools (`xcode-select --install`) and Rust through rustup. `build_app` offers to install Rust if it is missing.

```bash
./build_app
```

It builds the web client, compiles the server, puts it inside the app and bundles:

- FormSocial.app under src-tauri/target/release/bundle/macos
- a .dmg under src-tauri/target/release/bundle/dmg, named `FormSocial_[version]_aarch64.dmg` (or `_x64` on an Intel Mac)

Open it with `open src-tauri/target/release/bundle/macos/FormSocial.app`, or copy it to Applications. The first build of the Rust part takes a few minutes; later builds are quicker.

| Option | What it does |
| --- | --- |
| `--server-only` | stop after the server binary (formsocial in the bin folder), as before 0.4.0 |
| `--bundles app` | the .app only, no .dmg |
| `--debug` | a debug build, quicker to compile |
| `--skip-web` | reuse the web client already in `web/dist` |
| `--clean` | clear the Rust build cache first |
| `--yes` | answer yes to installing Rust |

The app is not signed with an Apple Developer certificate. The first time, macOS may say it cannot check the app: open it with a right-click, Open, or allow it in System Settings, Privacy and Security.

### On Linux and Windows

On Linux the same `./build_app` makes a `.deb` and an `.AppImage`; it needs WebKitGTK 4.1 and offers to install the build packages with apt-get.

The AppImage adds itself, with its icons, to your applications menu the first time it starts (`~/.local/share/applications/ai.nodemode.formsocial.desktop`), and keeps the entry pointing at the AppImage when you move the file. A notice says so once and offers Remove; Settings, General, "Add to the applications menu (AppImage)" turns it off or on at any time. The `.deb` installs its own entry, so this does nothing there.

On Windows (from 0.6.0) run `./build_app` in Git Bash. It needs Go, Node, Rust through rustup with the MSVC toolchain (`rustup default stable-msvc`) and the Visual Studio C++ build tools. It compiles formsocial.exe in the bin folder, puts it inside the app as `formsocial-server-x86_64-pc-windows-msvc.exe` and bundles an NSIS installer under src-tauri/target/release/bundle/nsis. Releases from formcompiler also carry a portable zip that runs without installing. The window uses WebView2, which Windows 10 and 11 carry.

What differs on Windows: the agent dock's terminals and agent programs run in the Windows pseudo console (ConPTY), which needs Windows 10 version 1809 or later; the shell tab is PowerShell, else COMSPEC. The server is given the computer's PATH as it is, so `ffmpeg` and `ffprobe` must be on it. The data folder is `FormSocial` in your user folder.

## What the app does when it starts

1. Shows the splash.
2. Starts the server inside the app with `FORMSOCIAL_DESKTOP=1`, the data folder `~/FormSocial` and the address `127.0.0.1:8790`. If that port is busy, the server takes a free one and tells the app which.
3. Gives the server your login shell's PATH, so `ffmpeg`, `ffprobe`, `claude`, `codex` and the other agent programs installed with Homebrew or npm are found even though the app was opened from Finder.
4. Opens the window with a one-time key, which signs it in as the owner. The first start makes the owner, named after your Mac user. There is no password to set.
5. Keeps the splash up until the first screen is drawn, so the window never opens blank.

Quitting the app stops its server. If the app is force-quit or crashes, its server notices within about two seconds and stops on its own.

To use another data folder, start the app from Terminal with `FORMSOCIAL_DATA=/path/to/folder open -a FormSocial`. The browser version still works as before: `./formsocial`, then `http://localhost:5760`.

## Connect your posts and files

File, Connect a Folder (or Import on Home, or Cmd+I) opens Import and connect. There are three kinds:

| Kind | Choose | What becomes of it |
| --- | --- | --- |
| Social posts folder | the folder that holds one folder per post or series, each with clips and a caption.txt file | a post per folder, its clips and pictures attached |
| Voice-over scripts | the voice-over scripts Markdown file (VO_SCRIPTS.md in the FormAI set) | a timed script per post, matched to the posts by their clips |
| X post kit | the post kit HTML file | an X variant per post in the kit |

Connect the social posts folder first: the scripts and the kit attach to the posts it makes.

In the app, Choose... opens the Mac's own folder or file picker. In a browser, type the full path on the computer that runs the server.

With Keep it in sync on (the default), the folder or file is connected:

- it is imported at once;
- every 30 seconds FormSocial checks the names, sizes and times of its files, and imports it again when something changed, so a new post folder or a new clip shows up on its own;
- importing again updates what is there and adds what is new; it never makes a second copy of a post or a clip.

The Connected list at the top of the dialog shows each source, when it was last synced and what came in. Its switch turns syncing off or on, Sync now imports it at once, and Disconnect stops watching it. Posts it brought in stay. A folder that was moved or renamed, or is on a drive that is not plugged in, shows as not found and keeps its last report; connect it again at its new place.

With Keep it in sync off, the button says Import once and nothing is remembered.

Clips and pictures are copied into `~/FormSocial/media` when imported, so a post keeps its files even if the source folder changes later.

## Menus

Since v0.9.0 the menus are built from the window's one command list (`web/src/ui/frame/menus.ts`): File, Edit, View, Post, Audio, Publish, Agents, Window and Help, the same labels and shortcuts as the command palette ([[User-Manual]] lists every item).

- **macOS:** every menu is in the Mac's menu bar (`web/src/ui/frame/native-menu.ts`), after a FormSocial menu, and none is drawn in the window.
- **Windows and Linux:** the window has no system frame; FormSocial draws its own titlebar with the menus, the title and the window buttons (`src-tauri/src/titlebar.rs`, `web/src/ui/frame/caption.ts`). On Linux, Settings, General, Titlebar, "Use the desktop's titlebar" (also Window > Use the Desktop's Titlebar) gives the desktop's titlebar back, with the menus in a row under it.

Earlier versions had a Help, Show the Data Folder item; it is gone. `./formsocial where` (or Settings, General, Server) shows the data folder.

## Interface size

Settings, Appearance, Interface size makes everything in the window larger or smaller: 75, 90, 100, 110, 125 or 150%, or any value from 50 to 200%. View, Zoom In, Zoom Out and Actual Size do the same, with Ctrl or Cmd and plus, minus or 0. The desktop app uses the window's own page zoom, so text stays sharp and each monitor's own scaling still applies, and it keeps the size between starts and applies it before the window is drawn. In a browser the size is kept in that browser.
