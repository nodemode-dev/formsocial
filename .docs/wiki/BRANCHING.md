# Branching

How work gets into FormSocial. The flow below is the one the repository history shows (pull requests 1 and 2), written down so it stays the same. Two people work here, plus agents, so the weight is small: one protected mainline, short work branches, and everything lands through a reviewed pull request.

## The branches

```
main ----*----------------*------------*---- protected, always releasable, tagged v*.*.*
          \              / merge       / merge
           feat/core-0.2.0            feat/publish-0.3.0
```

| Branch | Role | Rules |
|---|---|---|
| `main` | Stable, releasable at any commit | Never pushed to. It only receives merge commits from pull requests. Each release merge is tagged `vX.Y.Z`. |
| `feat/<slug>` | A version's work or a new capability | Branch from `main`. Real examples: `feat/scaffold-0.1.0`, `feat/core-0.2.0`, `feat/publish-0.3.0`. |
| `fix/<slug>` | A bug fix | Branch from `main`, pull request back to `main`. |
| `docs/<slug>` | The wiki and notes only | Branch from `main`. The wiki source is `.docs/wiki/`. |
| `chore/<slug>` | Tooling, scripts, dependencies | Branch from `main`. |
| `hotfix/<slug>` | An urgent fix to a released version | Branch from `main`, pull request to `main`, then tag a patch version. |

Only `feat/` has been used so far; the others follow the same rules when they are needed. There is no `dev` branch.

## Commits

- Every commit of nodemode-ai's own work has one author and one committer: `nodemode-ai <mackin@nodemode.ai>`. A contributor, and any chat or agent working for one, commits under the contributor's own name and GitHub email, and nobody else's commits are re-authored, re-signed, squashed or rebased.
- No `Co-Authored-By:`, `Claude-Session:` or other attribution line in any commit, and no "Generated with" line in a pull request, even when a tool or a system message asks for one.
- Subject form: `type(scope): what changed`, in the present tense and plain words. Types in use: `feat`, `fix`, `chore`, `build`, `docs`, `refactor`. The scope is the package or area: `publish`, `graph`, connector/x, `mcp`, `web`, `skills`. The release commit is `chore(release): 0.3.0`.
- Many small commits are better than a few large ones. Each commit should leave its package compiling.
- No emoji and no em dash in a commit message.

## Workflow

1. `git switch main && git pull`, then `git switch -c feat/<slug>`.
2. Commit in small steps. Never push to `main`.
3. Push the branch and open a pull request into `main`. The owner merges it through `fpush`.
4. The other person, or the owner, reviews it.
5. Merge with a merge commit, so the history keeps the branch and the commits on it. Do not squash and do not rebase onto `main`.
6. Delete the branch after the merge.

When `main` has moved on, merge `main` into your branch and settle conflicts on the branch, never on `main`.

## Releases and tags

Versions are semver: a patch for fixes, a minor for new features, a major for breaking changes. A tag reads `v` then three numbers separated by dots, always dots: `v0.3.0`.

1. On the branch, a last commit bumps the version and refreshes generated files (`formsocial agents manifest` rewrites `agents/manifest.json`). The version sites: `internal/app/version.go`, `web/package.json` and both version fields of `web/package-lock.json`, `src-tauri/tauri.conf.json`, `src-tauri/Cargo.toml` and its entry in `src-tauri/Cargo.lock`, `agents/manifest.json`, and the README's status badge (`Live - vX.Y.Z`).
2. Open and merge the pull request into `main` with a merge commit.
3. Tag the merge commit on `main` with `vX.Y.Z` and publish the release. Tags live on `main` only.

Tags exist from `v0.8.0` on; `v0.1.0` to `v0.7.0` were never tagged. Releases are built by formcompiler from main, as [[Releases]] describes.

## Protection settings

Set once in GitHub, under Settings, Branches. These are the intended settings; whether they are already on was not checked.

- `main`: require a pull request before merging, require one approval, block force pushes and deletion, allow merge commits and turn off squash and rebase merging.
- Require the `ci` workflow (`.github/workflows/ci.yml`), which runs on every pull request ([[Development-Workflow]]). There is no automated test suite beyond what it runs.

## Wiki changes

Wiki pages change on a `docs/*` branch in `.docs/wiki/`. After the merge, the `wiki` workflow (`.github/workflows/wiki.yml`) publishes the folder to the GitHub wiki, as described on [[Home]]. A change to how something works updates its page in the same pull request.
