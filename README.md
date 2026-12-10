<h1 align="center">FormSocial</h1>

<p align="center">
  <b>Social posts for your own accounts: write, review, voice and publish.</b><br>
  One Go binary with the web client inside it and one SQLite file, self-hosted, for one person or a small team.
</p>

<p align="center">
  <img alt="version 0.5.0" src="https://img.shields.io/badge/version-0.5.0-eef0f4?style=flat-square">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-vanilla-3178C6?style=flat-square&logo=typescript&logoColor=white">
  <img alt="License: GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-3a3a3a?style=flat-square">
  <img alt="Status: released" src="https://img.shields.io/badge/status-released-3fb950?style=flat-square">
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-editor-light.webp">
    <img src="docs/images/formsocial-editor.webp" width="800" alt="FormSocial with a post open: The spring menu is here, a draft for the app Harbor Coffee, its caption and its cover picture of a cup of coffee, with the script, renders and review panels at the right">
  </picture>
</p>

<table>
  <tr>
    <td width="50%" valign="top"><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-publish-light.webp"><img src="docs/images/formsocial-publish.webp" alt="Publish, Accounts: the X, YouTube, Discord and Instagram cards, each with Add account and no account yet"></picture><br><b>Your accounts</b> · every platform starts empty; you add the accounts you post to.</td>
    <td width="50%" valign="top"><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/formsocial-posts-light.webp"><img src="docs/images/formsocial-posts.webp" alt="Posts: four drafts for Harbor Coffee, newest change first, with status filters along the top"></picture><br><b>Posts</b> · one library of posts, with a text per platform under each.</td>
  </tr>
</table>

The pictures show a made-up coffee shop, Harbor Coffee, typed into FormSocial 0.5.0 for them; the cup of coffee is scikit-image's CC0 sample photograph.

## What is here in 0.5.0

- **Posts** · a library and an editor with one text per platform and a live character count (X, YouTube, Instagram, Threads, TikTok, Reddit, Discord, Bluesky), clips in every size, and the X compose link.
- **Audio** · timed voice-over scripts, voices from your own ElevenLabs library, takes fitted to each line's window with overruns flagged, sound effects, music, a mix with ducking and one loudness target, and a render that puts the audio into every size of a clip without re-encoding the video.
- **Review** · request, approve or send back, threaded comments, and one markdown file of every script for review.
- **Agents** · a dock with terminals and Claude Code (the default), Codex, Cursor, Antigravity and Ollama, an MCP server with 69 tools over HTTP and stdio, and the `formsocial-harness` skills pack.
- **Publish** · one connector per platform: X (free compose link, or the paid API), YouTube, Instagram, Threads, Reddit, Discord, Bluesky, and TikTok as a hand-off. A plan that names every problem before anything goes out, dry runs, a confirm before each real post, and a history.
- **Recipes and webhooks** · a step graph that runs on a trigger (a post approved, a render ready, a GitHub release, a schedule, an incoming hook), six built-in recipes, and signed webhooks in and out with a delivery log.
- **The Mac app** · FormSocial.app with the server inside, a splash, the Mac menu bar, the window signed in, and the Mac's own pickers.
- **Your own accounts** · nothing is built in for any brand: each platform shows the account you connect, Reddit posts only to the subreddit you set, and the pronunciation rules start empty.
- **Importers and connected folders** · a folder of social posts, timed voice-over scripts in markdown, and an X post kit, each imported once or connected so its changes are imported on their own.
- **The Form family look** · the family tokens and 14 theme profiles, a menu bar, a command palette, Home, and Settings.

Nothing in this version has been run against a real platform or the live ElevenLabs API. Publishing was built from each platform's own documentation and exercised against stand-ins; ElevenLabs against a stand-in made from its documented responses. Turn on Dry run in Settings, Publishing to try an account without posting anything; every real post from the Publish screen asks for a confirm first, and an agent's publish is a dry run unless it is told otherwise. What still needs a first try with a real account is listed per platform in `.docs/wiki/Publishing-Platforms.md`.

## Agents

```bash
./formsocial agents install --dry-run    # what it would add to each agent program found here
./formsocial agents install              # adds FormSocial's MCP server to them
./formsocial agents skills ~/my-project  # writes the formsocial-harness skills pack into a project folder
FORMSOCIAL_MCP_TOKEN=fsl_... ./formsocial mcp   # the MCP server over stdio, bridged to the running server
```

Make the token in Settings, Agents. An agent started from FormSocial's own dock can use every tool; an agent that connects from outside can read, and can change things only after you choose Allowed in Settings, Agents.

## The Mac app

Needs Go 1.26 or newer, Node 22 or newer, the Xcode Command Line Tools and Rust through rustup (`build_app` offers to install it). ffmpeg and ffprobe are needed for audio and video work (`brew install ffmpeg`).

```bash
./build_app
open src-tauri/target/release/bundle/macos/FormSocial.app
```

It builds FormSocial.app and a .dmg with the server inside. The window opens signed in, your data lives in `~/FormSocial`, and File, Connect a Folder links your posts folder, scripts and post kit so changes to them are imported on their own. See `.docs/wiki/Desktop-App.md`.

## Quick start in a browser

```bash
./formsocial_oc_install
./formsocial
```

Then open `http://localhost:5760`. The first person to sign in creates the owner account. `./build_app --server-only` builds the server alone as `bin/formsocial`.

## Ports

| What | Address | Note |
| --- | --- | --- |
| Server | `http://127.0.0.1:8760` | `FORMSOCIAL_ADDR` changes it; `/healthz` answers when it is up |
| Development client | `http://localhost:5760` | Vite, local only (`server.host` is false), proxies `/api` and `/mcp` to the server |

## Commands

| Command | What it does |
| --- | --- |
| `./formsocial` | server and development client together |
| `./formsocial where` | prints the address, the data folder and every setting it reads |
| `./formsocial version` | prints the version |
| `./build_app` | builds the web client, the server at `bin/formsocial`, and FormSocial.app with the server inside |
| `./build_app --server-only` | the web client and `bin/formsocial` only |
| `make check` | `go vet` and the TypeScript check |

## Where things live

| Path | What |
| --- | --- |
| `cmd/formsocial/` | the program and its verbs |
| `internal/contract/` | every shared type and service interface; the one place the parts meet |
| `internal/server/server.go` | where modules are wired, by hand |
| `internal/store/migrations/` | numbered SQL, embedded in the binary |
| `web/src/api/types.ts` | the same types for the web client |
| `web/src/views/<area>/` | one folder per section, registered in `web/src/views/registry.ts` |
| `web/src/ui/theme/` | colour and spacing tokens, and the one z-index scale |
| `data/` | the database, media, audio, renders and `secret.key` (never committed) |

## Licence

GPL-3.0-only. Copyright (C) 2026 NodeAgentc, Inc. See `LICENSE`, `NOTICE` and `LICENSES.md`.
