<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/app-icon/formsocial-dark-256.png">
    <img src="assets/app-icon/formsocial-light-256.png" width="128" height="128" alt="FormSocial icon: a paper plane drawn as one pink to violet ribbon, on a dark tile in dark mode and a light tile in light mode">
  </picture>
</p>

<h1 align="center">FormSocial</h1>

<p align="center">
  <b>Social posts for your own accounts; the publishing app of the Form family.</b><br>
  Write a post once with a text per platform, review it, give its video a voice and publish it,<br>
  from one Go binary and one SQLite file you host yourself. No brand built in, and agents drive it over MCP.
</p>

<p align="center">
  <img alt="Status: Live - v0.10.2" src="https://img.shields.io/badge/status-Live%20--%20v0.10.2-2ea043?style=flat-square">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-Vite-3178c6?style=flat-square&logo=typescript&logoColor=white">
  <img alt="macOS, Windows, Linux" src="https://img.shields.io/badge/macOS%20%C2%B7%20Windows%20%C2%B7%20Linux-Tauri%202-2f7bf5?style=flat-square">
  <img alt="License: GPL-3.0-only" src="https://img.shields.io/badge/license-GPL--3.0--only-3a3a3a?style=flat-square">
  <a href="https://github.com/nodemode-dev/formcompiler/releases?q=formsocial-v&expanded=true"><img alt="Latest release: 0.10.2" src="https://img.shields.io/badge/release-0.10.2-3fb950?style=flat-square"></a>
</p>

<p align="center">
  <a href="#download"><b>Download FormSocial</b></a> ·
  <a href="#run-it-from-source">Run it from source</a>
</p>

<br>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-home-light.webp">
    <img src="docs/images/formsocial-home.webp" alt="FormSocial's Home: Start a post with New post, Paste a script and Use your agent, the platforms X, YouTube, Instagram, Threads, TikTok, Reddit, Discord and Bluesky, the Pipeline of draft, in review, approved, scheduled, published and archived posts, and the sections Posts, Audio, Review, Publish and Recipes on the left" width="100%">
  </picture>
  <br>
  <sub>Home: start a post, see every post's stage in the pipeline, and what waits for your review.</sub>
</p>

<p align="center">
  <a href="#features">Features</a> ·
  <a href="#everything-in-the-box">In the box</a> ·
  <a href="#part-of-the-form-family">Form family</a> ·
  <a href="#built-for-agents">Agents</a> ·
  <a href="#under-the-hood">Under the hood</a> ·
  <a href="#download">Download</a> ·
  <a href="#run-it-from-source">Run from source</a>
</p>

<br>

<table>
  <tr>
    <td width="25%" valign="top"><h3>Your own accounts</h3>No brand is built in. Every platform starts with no account until you add yours, and the pronunciation rules start empty.</td>
    <td width="25%" valign="top"><h3>Plan before you post</h3>Every publish is planned first and names every problem, with dry runs, a confirm before each real post and a history.</td>
    <td width="25%" valign="top"><h3>One binary, one file</h3>The server, the web client and the database are one program and one SQLite file you back up as one folder.</td>
    <td width="25%" valign="top"><h3>Agent-ready</h3>69 MCP tools over HTTP and stdio, for the agents in its own dock and for any agent you allow.</td>
  </tr>
</table>

<br>

## Features

<table>
  <tr>
    <td width="50%" valign="top">
      <picture>
        <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-editor-light.webp">
        <img src="docs/images/formsocial-editor.webp" alt="FormSocial with a post open: The spring menu is here, a draft for the made-up coffee shop Harbor Coffee, its caption and its cover picture of a cup of coffee, with the script, renders and review panels at the right" width="100%">
      </picture>
      <br><sub>A post open in the editor, with its script, renders and review beside it.</sub>
      <h3>One post, every platform</h3>
      One text per platform with a live character count (X, YouTube, Instagram, Threads, TikTok, Reddit, Discord, Bluesky), clips in every size, and the X compose link.
    </td>
    <td width="50%" valign="top">
      <picture>
        <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-posts-light.webp">
        <img src="docs/images/formsocial-posts.webp" alt="Posts: four drafts for Harbor Coffee, newest change first, with status filters along the top" width="100%">
      </picture>
      <br><sub>Posts: one library, filtered by where each post stands.</sub>
      <h3>Review built in</h3>
      Request, approve or send back, threaded comments, and one markdown file of every script for review. Voice-over, sound effects and music come from your own ElevenLabs account.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <picture>
        <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-publish-light.webp">
        <img src="docs/images/formsocial-publish.webp" alt="Publish, Accounts: the X, YouTube, Discord and Instagram cards, each with Add account and no account yet" width="100%">
      </picture>
      <br><sub>Publish, Accounts: every platform starts empty.</sub>
      <h3>Publish to your accounts</h3>
      One connector per platform: X (the free compose link or the paid API), YouTube, Instagram, Threads, Reddit, Discord, Bluesky, and TikTok as a hand-off.
    </td>
    <td width="50%" valign="top">
      <picture>
        <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-recipes-light.webp">
        <img src="docs/images/formsocial-recipes.webp" alt="Recipes: the built-in recipes, among them Approved: render, then publish everywhere it fits; Dry run everything; GitHub release published: draft a post; Post to X by compose link and Discord; and Publish at its time, each with its trigger, its steps and a switch" width="100%">
      </picture>
      <br><sub>Recipes: step lists that render, publish and call webhooks for you.</sub>
      <h3>Recipes and webhooks</h3>
      A step graph that runs on a trigger (a post approved, a render ready, a GitHub release, a schedule, an incoming hook), with signed webhooks in and out and a delivery log.
    </td>
  </tr>
</table>

## Everything in the box

<table>
  <tr>
    <td width="33%" valign="top"><h4>Write and review</h4>Posts with a text per platform · Live character counts · Clips in every size · Request, approve, send back · Threaded comments · Scripts for review in one markdown file · Importers and connected folders</td>
    <td width="33%" valign="top"><h4>Voice and render</h4>Timed voice-over scripts · Your ElevenLabs voices · Takes fitted to each line · Sound effects and music · A mix with ducking and one loudness target · Audio rendered into every size without re-encoding the video · FormCut project export</td>
    <td width="33%" valign="top"><h4>Publish</h4>X · YouTube · Instagram · Threads · Reddit · Discord · Bluesky · TikTok hand-off · Plans that name every problem · Dry runs · A confirm before each real post · History · Recipes · Signed webhooks in and out</td>
  </tr>
</table>

Nothing in this version has been run against a real platform or the live ElevenLabs API: publishing was built from each platform's own documentation and exercised against stand-ins. Turn on Dry run in Settings, Publishing to try an account without posting anything; an agent's publish is a dry run unless it is told otherwise. What still needs a first try with a real account is listed per platform in [`.docs/wiki/Publishing-Platforms.md`](.docs/wiki/Publishing-Platforms.md).

## Part of the Form family

FormSocial is a Form app, with the family's look, menu bar, command palette and agent dock.

| App | What it does with FormSocial |
| --- | --- |
| [FormCut](https://github.com/nodemode-dev/formcut) | Opens a post's FormCut project export, to fine-tune the edit and the mix by hand. |
| [FormVis](https://github.com/nodemode-dev/formvis) | Where the agent dock comes from. FormSocial carries dock 2.4.2, checked against its manifest; it was made in FormPDF and FormVis still has to take it. |
| [FormDeck](https://github.com/nodemode-dev/formdeck) | Where the window's commands, dropdowns and toasts come from. |
| [FormCompiler](https://github.com/nodemode-dev/formcompiler) | Builds and releases FormSocial for macOS, Windows and Linux. |

## Built for agents

```sh
./formsocial agents install --dry-run    # what it would add to each agent program found here
./formsocial agents install              # add FormSocial's MCP server to them
./formsocial agents skills ~/my-project  # write the formsocial-harness skills pack into a project folder
FORMSOCIAL_MCP_TOKEN=fsl_... ./formsocial run mcp   # the MCP server over stdio, bridged to the running server
./formsocial run mcp --check             # its name, version and tool count, as one JSON line
```

The MCP server has 69 tools over HTTP and stdio. Make a token in Settings, Agents. An agent started from FormSocial's own dock (terminals, Claude Code, Codex, OpenCode, Grok Build, Cursor, Antigravity and Ollama) can use every tool; an agent that connects from outside can read, and can change things only after you choose Allowed in Settings, Agents. The `formsocial-harness` skills pack lives in [`.claude/skills`](.claude/skills), mirrored byte for byte in `.agents/skills`. See [`AGENTS.md`](AGENTS.md).

### The assistant and your providers

The dock's chat can also answer through a language model provider you choose, working through the same FormSocial tools. It is off until you turn it on in Settings, Agents, Assistant and providers. The presets are OpenCode, OpenCode Go, Anthropic, OpenAI, xAI, Google, OpenRouter, Ollama and LM Studio, and you can add any provider that speaks the OpenAI API with its address, model and key. Keys are kept in the system keychain, or in an encrypted file whose key lives in your config folder when there is no keychain, and are sent only to their own provider.

### Menus and the titlebar

One command list feeds the menus, the shortcuts, the command palette and the assistant. On macOS the menus are only in the Mac's menu bar. On Windows and Linux FormSocial draws its own titlebar with the menus, the title and the window buttons; on Linux, Settings, General, Titlebar lets the desktop draw the titlebar instead, with the menus in a row under it. On Android the full menu row is at the top of the window.

## Android

FormSocial for Android is the same server and window as the desktop app, for Android 14 or newer on arm64, with desktop, tablet and phone layouts. `setup/build_android` builds `release-dist/formsocial-<version>-android-arm64.apk`; the APKs are released from FormCompiler like the desktop builds.

- The Go server runs inside the app on `127.0.0.1:8790`. Its keys are sealed with a data key held by the Android Keystore; if that key cannot be opened the app says why and does not start.
- Share videos and pictures from another app into FormSocial to start a post. Exports go through Android's save sheet.
- Connect for X and YouTube opens the sign-in in a Custom Tab and comes back to `http://127.0.0.1:8790/api/oauth/callback` on the device; FormSocial finishes the sign-in when you return. The platform must allow that address (for YouTube, a Desktop app OAuth client). Every other platform takes pasted details, so every platform can be signed in on Android.
- The dock's chat answers through the provider you choose. Ollama is reached by its address. Claude Code, Codex, OpenCode and Grok Build start in Termux once FormSocial may run commands there and `allow-external-apps=true` is set; terminals do not run inside the app.
- Mixing and rendering use FFmpeg from formai-binaries' Android release, which the APK carries. A build made without it says plainly that mixing and rendering are not in it; writing, voice-over, review and publishing work.

## Extensions

FormSocial does not host Form extensions: it has no Extensions menu, and FormPortal does not install into it. Its own way to add steps is recipes and webhooks, and agents reach everything over MCP as above.

## Under the hood

- **Server:** Go, one binary with the web client embedded and numbered SQL migrations in SQLite. Modules are wired by hand in `internal/server/server.go`; every shared type is in `internal/contract/`.
- **Window:** vanilla TypeScript and Vite, no framework; colours, spacing and the one z-index scale from `web/src/ui/theme/`. Each section is a folder in `web/src/views/`, registered in `web/src/views/registry.ts`.
- **Desktop:** a Tauri 2 shell that starts the server beside the window, built by `build_app` and `tools/build_desktop`.
- **Audio and video:** FFmpeg and FFprobe, found on your computer and run as separate programs (never bundled).
- **Data:** the database, media, audio and renders in the data folder (`data/` from a checkout, `~/FormSocial` in the app), never committed. Every token and key it keeps is in the system keychain, or, without one, in `secrets.sealed` there, sealed with a key kept in your config folder, never beside it. `formsocial where` says which.
- **Network:** only what you ask for: no telemetry, no update check, and the server listens on 127.0.0.1 unless you set `FORMSOCIAL_ADDR`. It talks to a platform when you connect an account or publish, to ElevenLabs with your own key, to GitHub when a recipe watches a release, and to the address of a webhook you add.

<!-- formbench:start -->
## FormBench

<p>
  <a href="https://formai.tools/benchmarks/formsocial/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://formai.tools/benchmarks/formsocial/score-dark.svg">
      <img src="https://formai.tools/benchmarks/formsocial/score.svg" alt="FormSocial's current FormBench scores: Parity and Beyond" width="720">
    </picture>
  </a>
</p>

How FormSocial compares with what it replaces and with its open rivals, check by check: [formai.tools/benchmarks/formsocial](https://formai.tools/benchmarks/formsocial/). The picture always shows the newest scores.
<!-- formbench:end -->

## Download

| Platform | Download | Release |
|---|---|---|
| macOS | [Download FormSocial for macOS](https://formai.tools/get/formsocial/macos) | [FormSocial releases on FormCompiler](https://github.com/nodemode-dev/formcompiler/releases?q=formsocial-v&expanded=true) |
| Windows | [Download FormSocial for Windows](https://formai.tools/get/formsocial/windows) | [FormSocial releases on FormCompiler](https://github.com/nodemode-dev/formcompiler/releases?q=formsocial-v&expanded=true) |
| Linux | [Download FormSocial for Linux](https://formai.tools/get/formsocial/linux) | [FormSocial releases on FormCompiler](https://github.com/nodemode-dev/formcompiler/releases?q=formsocial-v&expanded=true) |

All FormSocial builds are compiled and released from [FormCompiler](https://github.com/nodemode-dev/formcompiler) from its `apps/formsocial.json`; this repo holds the source. Windows has an installer and a portable zip from 0.6.0; from 0.8.0 the agent dock's terminals, agent programs, Install buttons and Claude Code chat work on Windows too, through the Windows pseudo console (ConPTY, Windows 10 1809 or later).

The app opens signed in as the owner, with your data in `~/FormSocial`. Add your accounts in Publish, Accounts.

## Run it from source

Prefer it in your browser, want it on a server, or want to contribute? Run it straight from this repo.

**Requires:** Go 1.26 or newer, Node 22 or newer and git; Rust through rustup only for the desktop app; FFmpeg and FFprobe for audio and video work (`brew install ffmpeg` or `sudo apt install ffmpeg`).

```sh
git clone git@github.com:nodemode-dev/formsocial.git
cd formsocial
./formsocial_oc_install    # the web client's packages
./formsocial               # the server and the development client, at http://localhost:5760
```

The first person to sign in creates the owner account. The server listens on http://127.0.0.1:8790 (`FORMSOCIAL_ADDR` moves it; `/healthz` answers when it is up), and `./formsocial where` prints the address, the data folder and every setting it reads. `./build_app` builds the web client, the server at `bin/formsocial` and the desktop app with the server inside; `./build_app --server-only` builds the server alone. On Windows run both in Git Bash: the server is `bin/formsocial.exe` and the desktop app an NSIS installer, built with Rust's MSVC toolchain. For a server a team reaches over a network, see [`.docs/wiki/Deploying-on-a-Private-Server.md`](.docs/wiki/Deploying-on-a-Private-Server.md).

> [!IMPORTANT]
> **Status:** built and released for macOS, Windows and Linux from FormCompiler, and runs from source anywhere Go runs. See [`CHANGELOG.md`](CHANGELOG.md).

**Contributing:** branch from `main`, keep changes to source here, and leave packaging and releases to FormCompiler. Read [`CLAUDE.md`](CLAUDE.md) first. See [`.docs/wiki/BRANCHING.md`](.docs/wiki/BRANCHING.md), [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`AGENTS.md`](AGENTS.md); report security issues as [`SECURITY.md`](SECURITY.md) says.

## Repository

| Path | What it is |
|---|---|
| `cmd/` · `internal/` | The Go server: posts, audio, review, publish, recipes, webhooks, MCP, the store |
| `web/` | Vite app: the window, its sections, the dock |
| `src-tauri/` · `tools/` | The Tauri 2 desktop shell · the desktop build |
| `examples/agents/` · `agents/` | MCP settings to copy into each agent program · the agent manifest |
| `docs/` · `.docs/wiki/` | README images · the wiki for every part |

Docs: [`.docs/wiki`](.docs/wiki) · Agents: [`CLAUDE.md`](CLAUDE.md), [`AGENTS.md`](AGENTS.md) · Contributing: [`.docs/wiki/BRANCHING.md`](.docs/wiki/BRANCHING.md)

<br>

---

## Maintainers

| Maintainer | Role |
|---|---|
| [@nodemode-ai](https://github.com/nodemode-ai) | Owner |
| [@gbarnai](https://github.com/gbarnai) | Co-owner |

Code owners are set in [`.github/CODEOWNERS`](.github/CODEOWNERS).

## License

FormSocial is licensed under the GNU General Public License, version 3 only ([`LICENSE`](LICENSE), SPDX `GPL-3.0-only`). Copyright (C) 2026 NodeAgentc, Inc. Every dependency and every family source is listed in [`NOTICE`](NOTICE) and [`LICENSES.md`](LICENSES.md).

<sub>Screenshot content: a made-up coffee shop, Harbor Coffee, typed into FormSocial 0.5.0 for these pictures; the cup of coffee is scikit-image's CC0 sample photograph.</sub>
