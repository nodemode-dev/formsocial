# Development Workflow

How changes to FormSocial are made, checked and merged. The branch model is on [[BRANCHING]] (and in `.docs/BRANCHING.md`); releases are on [[Releases]].

## Conventions

The house rules are in `CLAUDE.md` (and `AGENTS.md` for other agents). In short:

- **Read first.** `CLAUDE.md`, then `HASHOUT_LOG.md` (one line per decision, each naming its file, newest at the bottom) and `android/HASHOUT_LOG.md` for the Android shell.
- **No comments in source**, no commented-out code; the reason for a decision goes into the HASHOUT log, one line naming the file.
- **Surgical edits:** one region of one file at a time, by hand; no scripted, regex or bulk edits, no patch files.
- **The shape:** every shared type and interface in `internal/contract/`; a new module wired in `internal/server/server.go` and nowhere else; migrations numbered and never edited once shipped; one folder per section in `web/src/views/`, registered in `web/src/views/registry.ts`.
- **Never edit** `web/src/dock/` (the family dock, checked by its `MANIFEST.json`), the Android shared files beyond their package line, or `agents/manifest.json` by hand (`formsocial agents manifest` writes it).
- **The window:** mounts once and is patched in place, no flash; every colour and z-index from the tokens in `web/src/ui/theme/` and `web/src/ui/kit/tokens.css`; plain-word strings.
- **Secrets** only through `d.Services.Secrets` or `d.Services.Accounts.Credential`; never logged, returned or stored in clear.
- **Versions with dots:** `v0.9.1`.
- **Commits:** nodemode-ai's own work has one author and committer, `nodemode-ai <mackin@nodemode.ai>`; a contributor, and any chat or agent working for one, commits under the contributor's own name and GitHub email, and nobody else's commits are re-authored, re-signed, squashed or rebased. Conventional Commits (`feat`, `fix`, `chore`, `build`, `docs`, `refactor`) with the package as scope; no attribution trailer, no emoji, no em dash. The last commit of a release is `chore(release): X.Y.Z`.
- **No tests** unless the owner asks. Pieces are exercised with throwaway programs that are deleted.
- **Never against real platforms** from an agent session: no real post, account check or hook unless the owner asked for exactly that. Stand-in addresses (`FORMSOCIAL_*_API_BASE` and others, listed in `CLAUDE.md`) replace a platform for a scratch run.

## What CI checks

`.github/workflows/ci.yml` (`ci`) runs on pushes to main, on every pull request and by hand, on Ubuntu 24.04 with Go from `go.mod` and Node 22:

| Step | What it runs |
| --- | --- |
| Web client packages | `npm ci` in `web/` |
| TypeScript check | `npm run typecheck` |
| Web client build | `npm run build` (embedded into the server) |
| Go formatting | `gofmt -l cmd internal` must list nothing |
| go vet | `go vet ./...` |
| Server build and version | `go build` of the server into the bin folder, then its `version` command must name the version in `web/package.json` |

`.github/workflows/wiki.yml` publishes `.docs/wiki/` to the GitHub wiki after a merge to main.

There is no Go test suite and no audit step in CI. The desktop and Android builds run only in formcompiler.

## Local checks before a pull request

```sh
make check                              # go vet and the TypeScript check
gofmt -l cmd internal                   # must print nothing
go run ./cmd/formsocial agents manifest --check
cd web && npm run build
```

After changing a skill or an MCP tool, run `go run ./cmd/formsocial agents manifest` and commit what it writes, and change both skill copies (`.claude/skills/` and `.agents/skills/`) together. A new sub-skill also needs its name in `SubSkills` in `internal/agentkit/manifest.go`.

## Pull requests

Branch from main (`feat/[slug]`, `fix/[slug]`, `docs/[slug]`, `chore/[slug]`), commit in small steps, never push to main, and open a pull request into main. The owner merges with a **merge commit** through `fpush`, never squashed or rebased. Code owners are in `.github/CODEOWNERS`.

## Related

[[BRANCHING]] · [[Releases]] · [[Troubleshooting]] · [[Architecture]]
