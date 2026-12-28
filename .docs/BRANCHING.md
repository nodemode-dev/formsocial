# Branching and releases

FormSocial is maintained by two owners and agents working on their behalf. The model is light: one protected release branch, short work branches, everything through a reviewed pull request, and releases built by formcompiler. The wiki page `.docs/wiki/BRANCHING.md` carries the same model with the repository's history.

## The branches

```
main ──●──────────●──────────●─────── protected, always releasable, tagged v*.*.*
        \        / (merge commit)        \
         feat/[slug], fix/[slug],         compile_vX.Y.Z   made by formai-build only
         docs/[slug], chore/[slug]
```

| Branch | Role | Rules |
| --- | --- | --- |
| `main` | Stable, releasable at any commit | Never pushed to directly; only merge commits from pull requests. The `ci` workflow must pass |
| `feat/[slug]` | A version's work or a new capability | Branch from `main`, for example `feat/android-suite-0.9.0` |
| `fix/[slug]` | A bug fix | Branch from `main`, for example `fix/android-build-0.9.1` |
| `docs/[slug]` | README, HASHOUT, this wiki | Branch from `main` |
| `chore/[slug]` | Tooling, scripts, dependencies | Branch from `main` |
| compile_vX.Y.Z | The commit formcompiler builds | Created by the maintainer's `formai-build` only, never by hand or by an assistant |

## Workflow

1. `git switch main && git pull`, then `git switch -c feat/[slug]`.
2. Commit in small steps: `type(scope): what changed`, no attribution trailer, no emoji, no em dash. nodemode-ai's own work has one author and committer, `nodemode-ai <mackin@nodemode.ai>`; a contributor, and any chat or agent working for one, commits under the contributor's own name and GitHub email, and nobody else's commits are re-authored, re-signed, squashed or rebased.
3. A series that releases ends with `chore(release): X.Y.Z` holding every version site (the wiki's Releases page lists them).
4. Open a pull request into `main`. The owner merges it with a **merge commit** through `fpush`. Never squash and never rebase onto `main`.
5. Delete the branch after the merge.

## Versions and tags

Semver, written with dots: `internal/app/version.go` holds `0.9.1`, the tag reads `v0.9.1`. Tags are `v` then three dot-separated integers, never underscores or hyphens, and live on `main` only. Tags exist from `v0.8.0`. A published release is never replaced.

## Wiki

The wiki is edited only in `.docs/wiki/`, never in the GitHub wiki UI; `.github/workflows/wiki.yml` publishes the folder when it changes on `main`. The GitHub wiki must have one page created by hand once before the first publish.

## GitHub settings

- Default branch: `main`.
- `main`: require a pull request and one approval, require the `ci` check, block force pushes and deletion, allow merge commits only. Code owners are in `.github/CODEOWNERS`.
