# Publishing

Publishing sends a post's platform texts, with the right video or picture, to the accounts the owner connected. Each platform has its own connector. Setup for each platform, what it needs and what is unconfirmed is on [[Publishing-Platforms]]. No connector has been run against a real platform: all eight were exercised only against stand-in servers built from the platforms' documented requests and answers.

## Layout

| Path | What lives there |
|---|---|
| `internal/connector/<platform>/` | one package per platform: `x`, `youtube`, `instagram`, `threads`, `tiktok`, `reddit`, `discord`, `bluesky` |
| `internal/publish/` | the connector registry, asset picking, the plan, the `publish.variant` job, accounts check, OAuth sign-in |
| `internal/links/` | short-lived public media links and the /public/media/ route |
| `internal/contract/publish.go` | `Connector`, `OAuthConnector`, `Publishing`, `Links` and their types |
| `internal/store/migrations/0002_publish.sql` | publications, media links, hook deliveries, recipes and runs |
| `internal/server/server.go` | the list where each connector is registered |
| `web/src/views/publish/` | the Publish screen |

## The order of things

1. The plan. For each platform text the plan names the connector, the account, the file it would send, the count against the limit and every problem, blocking ones first. The screen and the publish call use the same code, so the plan shows what will happen.
2. A dry run. Publishing defaults to a dry run in the agent tools. A dry run does the checks and any sign-in the platform needs, sends nothing public, records a publication marked as a dry run, and sends no hook event.
3. A real post. It needs the post to be approved or scheduled. The same text is refused if it is already published, and only one real publish per text may be queued or running.
4. The result is one publication with a state.

## States

| State | Meaning |
|---|---|
| `queued`, `running` | on its way |
| `published` | the platform took it; the link is saved on the publication and the text is marked published |
| `pending` | the platform has it and is still working (Instagram and Threads process video). The Instagram connector says a later check will finish it; no step in the publishing service that does this was found, so look at the account on the platform before posting again |
| `handoff` | FormSocial cannot post for you (X compose link, TikTok): the publication holds an address to open, the text to copy, the file and the steps |
| `failed` | one plain sentence says why. A refused sign-in also marks the account expired |

## Which file is sent

For video, the connector's size list decides: the first attached clip in its preferred size wins, and its newest ready render (the one with the voice-over) is used instead of the silent original. If no clip fits, nothing is sent and the plan says so rather than sending a wrong size. A silent clip is allowed with a warning. Pictures are used only when the connector takes pictures and the post has no clip.

## Public links

Instagram and Threads fetch each picture or video from a link instead of taking an upload. FormSocial makes a link that lasts 15 minutes by default (24 hours at most) under `FORMSOCIAL_PUBLIC_URL`, which must start with `https://`. Only a hash of the link's token is stored. Anyone with the link can fetch that one file until it runs out; an unknown or expired link answers the same 404. See [[Deploying-on-a-Private-Server]].

## Settings

| Setting | Effect |
|---|---|
| `publish.dry_run` on | every publish is a dry run, whatever is asked |
| `publish.members` on | members, not only owners, may publish |

Reading plans and publications works for anyone signed in.

## The contract

1. A connector never logs or returns a credential. A refreshed token goes back in `PublishResult.Credential` and the service stores it, even when the publish failed.
2. A connector reads its API address from an environment variable with the real address as default, so a stand-in can replace it.
3. A sentence a person sees names the platform and says what to do next.
4. A refused sign-in is `httpx.Fail(401, "unauthorized", ...)`, so the account is marked expired.
5. To add a connector see the five steps in `CLAUDE.md`.

## Related

[[Publishing-Platforms]] · [[Recipes-and-Webhooks]] · [[Agents-and-MCP]]
