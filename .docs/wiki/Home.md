# FormSocial Wiki

FormSocial is a private, self-hosted app for two people at one company. They write and review social posts, make voice-over, sound effects and music with their own ElevenLabs account, put that audio into every size of a post's silent video, and publish to eight platforms. It is one Go binary with a vanilla TypeScript web client inside it and one SQLite file.

**Current version:** v0.3.0 · **Stack:** Go 1.26, vanilla TypeScript, SQLite · **Team:** two people and their agents

## Status at a glance

Nothing in FormSocial has been run against a live ElevenLabs account or a live social platform yet. Every outside service was tried only against a stand-in server made from the service's documented requests and answers. "In testing" below means exactly that.

| Area | State |
|---|---|
| Sign-in, sealed secrets, jobs, events, settings | Working · see [[Getting-Started]] |
| Posts, per-platform texts, review | Working against its own data · see [[Posts-and-Review]] |
| Voice-over, sound, mix and render | **In testing** · ElevenLabs only as a stand-in · see [[Voice-over-and-Render]] |
| Publishing to eight platforms | **In testing** · stand-ins only, several platform facts unconfirmed · see [[Publishing]] |
| Recipes and webhooks | **In testing** · built-ins tried with fakes for publishing and hooks · see [[Recipes-and-Webhooks]] |
| Agents and the MCP server (67 tools) | **In testing** · no real agent program was run against it · see [[Agents-and-MCP]] |
| Private server deployment | Written from the code, **not yet tried** on a real server · see [[Deploying-on-a-Private-Server]] |
| Automated tests | None. The owner asked for none; pieces were exercised with throwaway programs that were deleted |

## Where to go

- New machine: [[Getting-Started]]
- Writing and reviewing: [[Posts-and-Review]] · [[Voice-over-and-Render]]
- Going public: [[Publishing]] · [[Publishing-Platforms]] · [[Recipes-and-Webhooks]]
- Agents: [[Agents-and-MCP]]
- Running it for real: [[Deploying-on-a-Private-Server]]
- History: [[Releases]]
- Branches, pull requests, tags: [Branching](https://github.com/nodemode-dev/formsocial/blob/main/.docs/BRANCHING.md)

## Editing this wiki

The source of truth is the `.docs/wiki/` folder in the main repository. Edit pages there on a `docs/*` branch and merge it through a pull request. To publish, clone `https://github.com/nodemode-dev/formsocial.wiki.git`, copy the contents of `.docs/wiki/` into it, commit and push. Direct edits in the GitHub wiki are overwritten by the next copy, so keep changes in the repository.

When a change alters how something works, update its page in the same pull request. A page that lags the code is worse than no page, because it is trusted.

Formatting rules: no emoji, no em dash (use an interpunct `·` or rewrite the sentence), plain words, real paths, and say plainly what is unconfirmed.
