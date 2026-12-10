# Releases

Versions follow semver. A tag reads `v` then three dot-separated numbers, such as `v0.3.0`, and lives on `main` only. See [[BRANCHING]]. The repository clone these pages were written from held no tags yet, so the tags still need to be made on the release merges.

## 0.5.0 · for anyone's own accounts

Branch `feat/public-0.5.0`. The first public release, built by formcompiler for macOS and Linux x64.

- No brand's accounts, handles, subreddit, Discord invite, links or pronunciation rules are built in; FormAI's own setup lives in the private `nodemode-dev/formsocial-internal`.
- Reddit needs the account's subreddit; a post kit's link comes from the kit.
- The owners' icon, the paper plane.
- `build_app --config` for formcompiler, and a `ci` workflow.
- The skill `import-formai` is `import-posts`.
- `CHANGELOG.md` carries the release notes from here on.

## 0.4.0 · the Mac app and connected folders

Branch `feat/desktop-0.4.0`.

- `./build_app` builds FormSocial.app and a .dmg, the same way Form.md does: a Tauri shell with the server inside. `--server-only` keeps the old behaviour.
- The window opens signed in with a one-time key; the first start makes the owner, named after the Mac's user. Data lives in `~/FormSocial`.
- The server gets the login shell's PATH, so ffmpeg and agent programs installed with Homebrew or npm are found when the app is opened from Finder.
- A splash until the first screen is drawn, the Mac menu bar, one copy of the app at a time, and the server stops when the app quits or dies.
- Connected folders: the social posts folder, the scripts file and the post kit can be connected from Import and connect. Choose... opens the Mac's picker. A connected source is imported at once and again within 30 seconds of any change; the Connected list shows each one live.
- Migration 0003 adds the connected sources.
- Version sites now include `src-tauri/tauri.conf.json` and `src-tauri/Cargo.toml`.
- Not checked on a Mac from here: the .app, the .dmg, the Finder picker and the menu bar were built and run on Linux only.

## 0.3.1 · the known gaps closed

Branch `fix/gaps-0.3.1`.

- A beat's chosen take is dropped when its line or its window changes, and the script leaves voiced.
- Confirming a hand-off closes older hand-offs for the same text. A dry run is never shown as published.
- Reddit: the 30-day clip link is a per-account choice that starts off. With it on, a clip is now really picked and linked; before, the link was never added.
- One platform list. Account fields come from each connector; the fields a connector fills in itself are not shown.
- MCP: `publish_plan` returns the server's plan; `recipe_delete` and `hook_create` added (69 tools).
- The skills pack is embedded in the binary; `formsocial agents skills [folder]` writes it into a project.
- An estimate says whether the credit number is known. An unset ElevenLabs key gives an empty voice list instead of an error.
- The look chosen in a browser is kept; the app-wide look is only the starting point. A member's look is no longer lost on reload.
- YouTube and Reddit: the variant's label field says it is the public title.
- Zero layout shift on Home, Posts, Publish, Recipes, Audio and Review under 4x CPU and a slow network (Publish was 0.11, a recipe page 0.076).
- Run for the first time in the final binary, against stand-ins: every connector end to end, Check again on a pending Instagram post, sign-in by Connect for X and YouTube, a signed GitHub release hook drafting a post, a member's limits, a scheduled post picked up by the scheduler, and the wiki's receiver example.
- Still not done: nothing was run against a real platform or the live ElevenLabs API.

## 0.3.0 · publishing, recipes and webhooks

Branch `feat/publish-0.3.0`.

- Publishing to eight platforms: X (compose link or paid API), YouTube, Instagram, Threads, Reddit, Discord, Bluesky, and TikTok as a hand-off. One connector package per platform under `internal/connector/`. See [[Publishing]] and [[Publishing-Platforms]].
- A publish plan that says what would go where and every problem, dry runs, publications with states, and short-lived public media links for Instagram and Threads.
- Webhooks in and out with signatures, retries, and a GitHub release hook, and a recipe engine with six built-in recipes. See [[Recipes-and-Webhooks]].
- 19 new MCP tools (67 in all), including `people_list` for finding a reviewer, and two new sub-skills in the `formsocial-harness` pack, publishing and recipes-and-hooks. See [[Agents-and-MCP]].
- Migration `0002_publish.sql`.
- Fixes to problems found by running 0.2.0 end to end: the models list with no key, script status following its sound, a whole-script read that can replace chosen takes and an estimate before it, a stale-screen check on status changes, post lists that fill their texts and clips, a posts summary, re-imports that keep scripts edited in the app, a user lookup by id, and a render that reports nothing changed.
- Not done: nothing was run against a real platform, a real receiver or a real GitHub. Several platform facts are unconfirmed and listed on [[Publishing-Platforms]]. A pending Instagram or Threads post is finished with Check again in the history; it does not finish on its own. There is no recipe delete tool and no way for an agent to create hooks.

## 0.2.0 · the working app

Branch `feat/core-0.2.0`, merged as pull request 2.

- Posts with one text per platform and live counts, an app catalogue, clips in every size, the X compose link, and statuses.
- Audio: timed voice-over scripts, voices from the owner's ElevenLabs library, takes fitted to their windows, sound effects and music, a mix with ducking and one loudness target, and renders in every size without re-encoding the video.
- Review: requests, decisions, comments and one Markdown export.
- Agents: the dock with terminals and a chat, an MCP server with 48 tools over HTTP and stdio, `formsocial agents install`, and the `formsocial-harness` pack with seven sub-skills.
- Importers for the FormAI demo set, and the Form family look.
- Everything was built against a stand-in for ElevenLabs.

## 0.1.0 · the scaffold

Branch `feat/scaffold-0.1.0`, merged as pull request 1.

- The Go binary, the router and module seam, one SQLite file with numbered migrations and the first schema, and one contract file for every shared type and service interface.
- Sign-in with an owner account, sealed secrets, the job queue and the event stream, and settings.
- The web shell with theme tokens, one z-index scale, inline icons and a typed API client.
- Install, boot and build scripts. GPL-3.0-only.

## Related

[[Home]] · [[BRANCHING]]
