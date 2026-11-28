# Recipes and Webhooks

A recipe is a saved graph of steps that FormSocial runs when something happens or when a person starts it. A webhook is a signed web call: outgoing (FormSocial calls an address you give it) or incoming (an outside system calls FormSocial). The recipe engine and hooks were exercised with fakes for publishing, rendering and hooks, never with a real platform, a real receiver or a real GitHub.

## Layout

| Path | What lives there |
|---|---|
| `internal/graph/` | step kinds, graph validation, the six built-ins, runs, the runner, the scheduler, the run log |
| `internal/graph/kinds.go`, `steps.go` | where a step kind is described and where it runs |
| `internal/hook/` | outgoing and incoming hooks, signing, the delivery worker, the address guard |
| `internal/contract/publish.go` | `Recipes`, `Hooks`, `RecipeGraph`, the event and trigger names |
| `web/src/views/graph/` | the Recipes screen |

## Triggers and the graph

Triggers: `post.approved`, `publish.time`, `review.requested`, `hook.received` and `manual`. A graph has `trigger` options (a hook trigger may match `hook_id`, `hook_kind`, `event`), `if` conditions that must all hold (`app_id`, `series`, `status`, `has_platform`, `has_video`, `trigger.<key>`), and `steps`. A step has an `id`, a `kind`, a `name`, a `with` map, `needs` (steps that finish first), and `on_fail`: `stop` (default), `continue`, or `retry:N` for 1 to 5 tries with growing waits. `with.when` runs a step only when its filled text is not empty, 0, no, false or off.

| Step kind | Does | Required |
|---|---|---|
| `render` | renders every size of the post | none |
| `publish` | publishes to named platforms or `all`; `dry_run` option | none |
| `webhook` | sends an outgoing hook | `hook_id` |
| `set_status` | moves the post, including approved to published | `status` |
| `wait_hook` | parks until a matching incoming hook, with a timeout (default 1440 minutes) | `hook_id` |
| `wait_minutes` | parks for 1 to 10080 minutes | `minutes` |
| `request_review` | asks a person to review | `reviewer_id` |
| `export_review` | builds the review Markdown (at most 20 KB) | none |
| `draft_post` | makes a draft post that later steps work on | `title` |
| `note` | writes a line into the run log | `text` |

Placeholders in a value: `{{post.title}}` and other post fields, `{{trigger.<key>}}`, `{{steps.<id>.<key>}}` for a step it needs, `{{run.id}}`, `{{recipe.name}}`. Filled values are never scanned again, so text from a hook cannot inject placeholders.

## The six built-ins

All are seeded off with fixed ids; Reset restores one.

| Id | Does |
|---|---|
| `builtin-approved-publish` | on approval: render, publish everywhere it fits, mark published if any platform took it |
| `builtin-publish-time` | the same at a scheduled post's publish time |
| `builtin-x-discord` | manual: X compose link and a Discord post |
| `builtin-review-webhook` | on review request: sends the post and reviewer to a webhook you choose first |
| `builtin-github-release` | on a GitHub release published: drafts a post from the release |
| `builtin-dry-run` | manual: render and prepare every platform without posting |

A hand-off does not count as published, so a post that only went out as an X compose link stays approved.

## How runs behave

A run is stored step by step. A wait step parks without holding anything, so it survives a restart. After a restart a run caught mid-step is marked failed with a sentence, and waiting runs go on waiting with their timers re-armed. A recipe already in a run's chain is refused, and a chain of 5 stops everything, so recipes cannot loop. A step with `on_fail` continue lets later steps run, but the run still ends failed so a failed platform shows. A manual run works on a recipe that is off.

## Webhooks

Nine events can go out: `post.created`, `post.status`, `review.requested`, `review.decided`, `render.ready`, `publication.done`, `publication.failed`, `run.finished`, `hook.received`. Only the owner creates, edits or deletes hooks; an agent with an owner token can list them, add an outgoing one and send a test.

An outgoing hook must be https (http only for localhost), cannot name a private or link-local address unless `hooks.allow_private` is on, and is checked again at send time. FormSocial posts the body `{"id","event","created_at","data"}` with headers `X-FormSocial-Event`, `X-FormSocial-Delivery` and `X-FormSocial-Signature: t=<unix seconds>,v1=<hex>`. Any 2xx counts as delivered. A failed send is tried up to 8 times (waits of 30 seconds, 2, 10 and 30 minutes, 2, 6 and 12 hours); 100 failed deliveries in a row turn the hook off.

### How a receiver verifies a call

1. Read the raw body bytes before parsing.
2. Take `t` and `v1` from `X-FormSocial-Signature`.
3. Compute HMAC-SHA256 with the hook's secret over `t`, a dot, then the raw body, as hex.
4. Compare with `v1` in constant time, and refuse a `t` more than 5 minutes from now.
5. De-duplicate on `X-FormSocial-Delivery`.

```
import hmac, hashlib, time

def verify(secret, header, body, now=None):
    now = now or time.time()
    parts = dict(p.split("=", 1) for p in header.split(","))
    mac = hmac.new(secret.encode(), parts["t"].encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(mac, parts["v1"]) and abs(now - int(parts["t"])) <= 300
```

This function was run in a receiver against real deliveries from FormSocial 0.3.1 and accepted all of them.

### Incoming hooks

Each incoming hook has an address `<public address>/hooks/in/<id>` and a secret shown once. A generic hook takes the same signature header as above. A `github` hook takes GitHub's `X-Hub-Signature-256: sha256=<hex>` over the raw body and reads the event from `X-GitHub-Event`. Repeats are answered "already received" and not run twice; a hook gets 60 calls a minute; the body may be 1 MB. Our signature code matched the test vector in GitHub's documentation.

### The GitHub release hook

To draft a post when you publish a GitHub release: make an incoming hook of kind `github`, put its address and secret in the repository's webhook settings with the release event, and turn on `builtin-github-release`. It matches hook kind `github`, event `release` and action `published`, and reads `release.name`, `release.tag_name`, `release.body` and `release.html_url`. Unconfirmed: GitHub's page was cut off before its release section, so the `published` action and these field names are not confirmed. Check one real delivery. A GitHub event over 1 MB is refused.

## The contract

1. A step kind is described in `internal/graph/kinds.go` and run in `internal/graph/steps.go`; validation reads the same description.
2. Anything that fires a recipe passes the context it was given, or the loop guard loses the chain.
3. Secrets are never returned except once at creation; hook lists show only whether one is set.

## Related

[[Publishing]] · [[Agents-and-MCP]]
