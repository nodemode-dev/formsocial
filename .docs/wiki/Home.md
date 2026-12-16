# FormSocial Wiki

FormSocial is a self-hosted app for one person or a small team, posting to their own accounts. They write and review social posts, make voice-over, sound effects and music with their own ElevenLabs account, put that audio into every size of a post's silent video, and publish to eight platforms. It is one Go binary with a vanilla TypeScript web client inside it and one SQLite file.

**Current version:** v0.5.0 · **Stack:** Go 1.26, vanilla TypeScript, SQLite · **Team:** one person or a small team, and their agents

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
| Android | Built by setup/build_android, not yet run on a device · see the README's Android section |
| Private server deployment | Written from the code · see [[Deploying-on-a-Private-Server]] |
| Automated tests | None. The owner asked for none; pieces were exercised with throwaway programs that were deleted |

## Where to go

- New machine: [[Getting-Started]]
- Writing and reviewing: [[Posts-and-Review]] · [[Voice-over-and-Render]]
- Going public: [[Publishing]] · [[Publishing-Platforms]] · [[Recipes-and-Webhooks]]
- Agents: [[Agents-and-MCP]]
- Running it for real: [[Deploying-on-a-Private-Server]]
- History: [[Releases]]
- Branches, pull requests, tags: [[BRANCHING]]

## Editing this wiki

The source of truth is the `.docs/wiki/` folder in the main repository. Edit pages there on a `docs/*` branch and merge it through a pull request. To publish, clone `https://github.com/nodemode-dev/formsocial.wiki.git`, copy the contents of `.docs/wiki/` into it, commit and push. Direct edits in the GitHub wiki are overwritten by the next copy, so keep changes in the repository.

When a change alters how something works, update its page in the same pull request. A page that lags the code is worse than no page, because it is trusted.

Formatting rules: no emoji, no em dash (use an interpunct `·` or rewrite the sentence), plain words, real paths, and say plainly what is unconfirmed.
