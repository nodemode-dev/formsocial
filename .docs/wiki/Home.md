# FormSocial Wiki

FormSocial is a self-hosted app for one person or a small team, posting to their own accounts. They write and review social posts, make voice-over, sound effects and music with their own ElevenLabs account, put that audio into every size of a post's silent video, and publish to eight platforms. It is one Go binary with a vanilla TypeScript web client inside it and one SQLite file.

**Current version:** v0.10.0 (from `internal/app/version.go`) · **Stack:** Go 1.26, vanilla TypeScript and Vite, SQLite, Rust and Tauri 2 (desktop shell), Kotlin (Android shell) · **Platforms:** macOS, Windows, Linux (desktop app, or the server in a browser), web (a private server), Android 14 or later on arm64 (in testing) · **Team:** one person or a small team, and their agents

## Status at a glance

FormSocial is built and released for macOS, Windows and Linux. Each outside service (ElevenLabs and the social platforms) is reached through the requests and answers its own documentation gives, and what a platform's own pages do not state is marked unconfirmed on the page for it.

| Area | State |
|---|---|
| Sign-in, sealed secrets, jobs, events, settings | Working · see [[Getting-Started]] |
| Posts, per-platform texts, review | Working against its own data · see [[Posts-and-Review]] |
| Voice-over, sound, mix and render | Released · your own ElevenLabs account · see [[Voice-over-and-Render]] |
| Publishing to eight platforms | Released · several platform facts unconfirmed · see [[Publishing]] |
| Recipes and webhooks | Released · see [[Recipes-and-Webhooks]] |
| Agents and the MCP server (69 tools) | Released · Claude Code, Codex, OpenCode, Grok Build, Cursor, Antigravity and Ollama in the dock, the assistant through your own provider · see [[Agents-and-MCP]] |
| Desktop app (macOS, Windows, Linux) | Released through formcompiler; own titlebar on Windows and Linux and the Mac menu bar since v0.9.0, **in testing** on real displays · see [[Desktop-App]] |
| The Assistant with your own provider (v0.9.0) | Released; not verified against a live provider for this wiki · see [[Manual-Assistant-and-Agents]] |
| Android (v0.9.0, FFmpeg since v0.9.1) | **In testing.** Built by `setup/build_android` in formcompiler's experimental job, not yet run on a device · see [[Android]] |
| Some menu items (v0.9.1) | **Not built.** About eighteen menu items have no command yet and stay greyed out · listed on [[User-Manual]] |
| Private server deployment | Written from the code · see [[Deploying-on-a-Private-Server]] |
| Automated tests | None. The owner asked for none; pieces were exercised with throwaway programs that were deleted |

## Where to go

- Using FormSocial (the user manual): [[User-Manual]], then [[Manual-Workspace]] · [[Manual-Posts]] · [[Manual-Audio]] · [[Manual-Review]] · [[Manual-Publishing]] · [[Manual-Recipes-and-Webhooks]] · [[Manual-Settings]] · [[Manual-Assistant-and-Agents]] · [[Manual-Android-and-Touch]] · [[Manual-Keyboard-Shortcuts]]
- New machine: [[Getting-Started]] · [[Desktop-App]]
- How the parts fit: [[Architecture]]
- Writing and reviewing: [[Posts-and-Review]] · [[Voice-over-and-Render]]
- Going public: [[Publishing]] · [[Publishing-Platforms]] · [[Recipes-and-Webhooks]]
- Agents: [[Agents-and-MCP]]
- Android: [[Android]]
- Running it for real: [[Deploying-on-a-Private-Server]]
- Conventions and CI: [[Development-Workflow]]
- History and how a release is made: [[Releases]]
- Branches, pull requests, tags: [[BRANCHING]]
- Something broke: [[Troubleshooting]]

## Editing this wiki

The source of truth is the `.docs/wiki/` folder in the main repository. Edit pages there on a `docs/*` branch and merge it through a pull request. The `wiki` workflow (`.github/workflows/wiki.yml`) publishes the folder to the GitHub wiki on every push to main that touches `.docs/wiki/`, and can be run by hand. Direct edits in the GitHub wiki UI are overwritten at the next publish, so keep changes in the repository. The GitHub wiki must have one page created by hand once before the first publish; until then the workflow stops and says so.

When a change alters how something works, update its page in the same pull request. A page that lags the code is worse than no page, because it is trusted.

Formatting rules: no emoji, no em dash (use an interpunct `·` or rewrite the sentence), versions written `v1.2.3` with dots, times in US Eastern, plain words, real paths, and say plainly what is unconfirmed.
