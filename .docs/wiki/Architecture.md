# Architecture

FormSocial is one Go program with a vanilla TypeScript client embedded in it and one SQLite file. The program serves the window, the API, the MCP server and the public media and hook routes; it runs jobs (voice-over, renders, publishing, recipes) in the background. Everything else is a shell around that program: the Tauri desktop window, the Android WebView, a browser tab, or an agent over MCP.

```
 browser tab / src-tauri window / Android WebView        agents (HTTP /mcp, or formsocial mcp on stdio)
                     |                                              |
                     v  127.0.0.1:8790                              v
   +--------------------------------------------------------------------------+
   | internal/server  (routes, sign-in, events)   internal/mcp  (69 tools)    |
   |   internal/contract  <- the one place slices meet                        |
   |   post  review  script  voice  render  media  publish  graph  hook  ...  |
   |   internal/job (queue)   internal/events (stream)   internal/store (SQL) |
   |   internal/secrets -> internal/formsecrets (keychain or sealed file)      |
   +--------------------------------------------------------------------------+
        |                |                   |                    |
   ElevenLabs        ffmpeg/ffprobe     internal/connector/*   internal/hook
   (your key)        (mix, mux)         (8 platforms)          (webhooks out and in)
```

## The parts

| Part | Where | Role |
| --- | --- | --- |
| Command | `cmd/formsocial/` | `serve`, `where`, `version`, `mcp`, `agents install`, `agents skills`, `agents manifest`; `keys.go` opens the key store |
| Wiring | `internal/server/server.go`, `internal/contract/` | Every module is wired by hand here; every shared type and service interface is in `contract` |
| Data | `internal/store/` and `internal/store/migrations/` | One SQLite file with numbered, embedded migrations |
| Sign-in | `internal/auth/`, `internal/account/` | Owner and members, sessions, the desktop window key |
| Posts and review | `internal/post/`, `internal/review/`, `internal/importer/` | Posts, variants, platform limits, review, the three imports ([[Posts-and-Review]]) |
| Audio | `internal/elevenlabs/`, `internal/script/`, `internal/voice/`, `internal/render/`, `internal/media/` | Voice-over, sound, mix and render ([[Voice-over-and-Render]]) |
| Publishing | `internal/publish/`, `internal/connector/`, `internal/links/` | Plans, publications, OAuth, public media links ([[Publishing]]) |
| Automation | `internal/graph/`, `internal/hook/` | Recipes and webhooks ([[Recipes-and-Webhooks]]) |
| Jobs and events | `internal/job/`, `internal/events/` | The job queue, the event stream the window listens to |
| Settings and secrets | `internal/settings/`, `internal/secrets/`, `internal/formsecrets/`, `internal/userfile/`, `internal/config/` | Server settings, the family key store, private files, `FORMSOCIAL_*` |
| Agents | `internal/mcp/`, `internal/agentkit/`, `internal/agentlookup/`, `internal/agentrun/`, `internal/dockapi/`, `internal/providers/` | MCP, agent configs and manifest, the program finder, terminals and chat, the dock's routes, providers and the Assistant ([[Agents-and-MCP]]) |
| Window | `web/` | Vanilla TypeScript and Vite: `web/src/ui/frame/` (the shell, menus, palette, Settings), `web/src/ui/kit/` (commands, menus, dialogs, tokens, themes), `web/src/views/` (one folder per section), `web/src/dock/` (the family dock, never edited) |
| Embedding | `embed.go`, `internal/static/` | The built client served by the binary |
| Desktop shell | `src-tauri/` | Splash, the server as a sidecar, the window, titlebar, menus, picker ([[Desktop-App]]) |
| Android shell | `android/`, `setup/build_android` | The server as `libformsocial_server.so` behind a WebView ([[Android]]) |
| Skills | `.claude/skills/formsocial-harness/`, `.agents/skills/`, `agents/manifest.json`, `examples/agents/` | The skill pack, its mirror, the generated manifest, sample agent configs |

## Top-level folders

| Path | What it is |
| --- | --- |
| `cmd/`, `internal/` | The Go program |
| `web/` | The window |
| `src-tauri/` | The desktop shell |
| `android/`, `setup/` | The Android shell and its build |
| `agents/`, `examples/` | The generated agent manifest and sample configs |
| `tools/` | `build_desktop`, the bundling half of `./build_app` |
| `assets/`, `docs/images/` | Icons and the README pictures |
| `formsocial`, `formsocial.bat`, `formsocial_oc_install`, `build_app`, `Makefile` | Run, install and build |

## How an action flows

1. The window runs a command by id (menu, key, palette or button); the command calls `web/src/api/client.ts`.
2. `internal/server` checks the session and hands the request to the module through its `contract` interface. A change is checked against the `rev` the client read (a stale one is a 409).
3. Anything slow (ElevenLabs, ffmpeg, a platform) becomes a job in `internal/job`; the answer returns at once.
4. The job reports progress on `internal/events`; the window's status bar and the open section patch in place.
5. A publish goes through `internal/publish` to the platform's connector; a finished publication can fire outgoing hooks and recipes.
6. An agent's tool call on `/mcp` goes through the same services, with the token's person and the outside-agent choice checked on every call.

## Related

[[Getting-Started]] · [[Desktop-App]] · [[Android]] · [[Agents-and-MCP]] · [[Development-Workflow]]
