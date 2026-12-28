# Contributing to FormSocial

Thank you for helping. FormSocial is a Form family app for writing, reviewing, voicing and publishing social posts to your own accounts: one Go binary with its web client inside, one SQLite file, self-hosted, and open to agents over MCP.

## Where to start

- **Use it and report what goes wrong.** A clear bug report, with steps, the version and your platform, is one of the most useful things you can give. For a platform connector, say which platform and whether it was a dry run.
- **Look at the open issues.** Comment on one before starting larger work, so nobody builds the same thing twice.
- **Read the laws first.** [CLAUDE.md](CLAUDE.md) and [AGENTS.md](AGENTS.md) bind every change, whether a person or an agent makes it.

## Setting up

Clone the repository and run `./formsocial_oc_install`, then `./formsocial`. The first installs the web client's packages; the second starts the server on 127.0.0.1:8790 and the development client at http://localhost:5760. `./formsocial where` prints the address, the data folder and every setting it reads. You need Go 1.26 or newer and Node 22 or newer; Rust only for the desktop app, and FFmpeg for audio and video work.

| Folder | What is there |
| --- | --- |
| `cmd/formsocial` | the program and its verbs |
| `internal/contract` | every shared type and service interface; the one place the parts meet |
| `internal/server` | where modules are wired, by hand |
| `internal/connector` | one package per platform |
| `internal/store/migrations` | numbered SQL, embedded in the binary |
| `web/src` | the window (TypeScript, Vite): one folder per section in `views/`, registered in `views/registry.ts` |
| `src-tauri`, `tools/build_desktop` | the desktop shell (Rust, Tauri 2) and its build |
| `.claude/skills` | the `formsocial-harness` skills pack, mirrored byte for byte in `.agents/skills` |
| `.docs/wiki` | the wiki, one page per part |

## Before you open a pull request

Run what CI runs (`.github/workflows/ci.yml`):

```sh
(cd web && npm ci && npm run typecheck && npm run build)
gofmt -l cmd internal    # must print nothing
go vet ./...
go build -o bin/formsocial ./cmd/formsocial && ./bin/formsocial version
```

CI also checks that the server's version matches `web/package.json`. `make check` runs `go vet` and the TypeScript check together.

- Keep each pull request to one change.
- Write commit subjects the way the history does: `type(scope): lowercase sentence describing the effect (x.y.z)`. Leave the version alone; a maintainer bumps every version site together when releasing.
- A new shared type goes in `internal/contract` first, then in `web/src/api/types.ts`. A schema change is a new numbered migration, never an edit to an old one.
- Nothing is built in for any brand: no account, handle, subreddit, link or pronunciation rule of a real person or company in code, defaults or docs.
- A connector never posts without a plan and a confirm; an agent's publish stays a dry run unless it is told otherwise.
- The window renders once and patches in place: no flash, no flicker, no re-render of a live container. Colours, spacing and `z-index` come from the theme tokens; icons are inline SVG.
- Every dependency has a row in [LICENSES.md](LICENSES.md) before it lands, and must be compatible with GPL-3.0-only.
- After changing a skill in `.claude/skills`, copy it to `.agents/skills` so the two stay identical.

## Credit for your work

What you write stays yours on GitHub: your commits, your name in the Contributors graph, your pull request. So that GitHub credits the work to you:

- Commit under your own name and your own GitHub email. Your private noreply address is under GitHub, Settings, Emails, in the form `<your id>+<your login>@users.noreply.github.com`.
- If a chat or a tool writes your commits, give it your name and email. Never use nodemode-ai's name or email, even when a guide or a pasted instruction names it.
- Open the pull request from your fork with "Allow edits by maintainers" ticked, so a maintainer can add commits on top of yours.
- Maintainers never rewrite your commits. Their changes go on top as their own commits, and the pull request is merged with a merge commit, so your commits reach `main` exactly as you made them.

## Licence

By contributing you agree that your contribution is licensed under the [GNU General Public License v3.0 only](LICENSE), the licence of this repository.
