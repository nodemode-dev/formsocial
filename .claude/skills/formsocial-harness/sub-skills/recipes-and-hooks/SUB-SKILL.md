---
name: recipes-and-hooks
description: "Reads and runs FormSocial recipes (step graphs that render, publish, notify and draft), reads their runs, and lists and tests webhooks. Use when the person asks what a recipe does, why a run failed, to run a recipe by hand, to turn one on or off, to change a recipe's steps, or to check a webhook. Covers the six built-in recipes, the graph shape, and what an agent cannot do with hooks."
---

# Recipes and hooks

## When to use

A recipe is a saved list of steps that FormSocial runs by itself when something happens (a post is approved, a publish time arrives, a review is requested, a webhook comes in) or when a person starts it. A run is one go at a recipe, with a result for every step. A hook is a webhook: outgoing (FormSocial calls an address) or incoming (an outside system calls FormSocial).

## Read first

1. `recipes_list`: every recipe with its trigger, whether it is on, and its `rev`.
2. `recipe_get` with `id`: the full graph.
3. `recipe_step_kinds`: the step kinds a graph may use, each with its fields and which are required.
4. `runs_list` with `recipe_id` or `post_id` and `limit`: recent runs, newest first, without steps.
5. `run_get` with `id`: one run with every step, its input, its output and its error.

## The six built-in recipes

All six are made off. Their ids are fixed. The person turns on the ones they want.

| Id | Trigger | What it does |
| --- | --- | --- |
| `builtin-approved-publish` | a post is approved | Renders every size, publishes to every platform the post has a text for, marks the post published when at least one platform took it. |
| `builtin-publish-time` | a scheduled post reaches its time | The same three steps. |
| `builtin-x-discord` | manual | Prepares the X compose link and posts to Discord. |
| `builtin-review-webhook` | a review is requested | Sends the post and the reviewer to one outgoing webhook. Needs a webhook chosen before it can be turned on. |
| `builtin-github-release` | an incoming GitHub hook reports a published release | Drafts a post from the release name and notes. |
| `builtin-dry-run` | manual | Renders and prepares every platform without posting anything. |

A hand-off (X compose, TikTok) does not count as published, so a post that only went out as an X compose link stays approved.

## Running one

`recipe_run` with `recipe_id`, and `post_id` when the recipe works on a post. It starts at once, even if the recipe is off, and answers with the run. Then `run_get` to follow it. A recipe that publishes does real posting: run `builtin-dry-run` first, and apply every rule in `sub-skills/publishing/SUB-SKILL.md`. Never run a recipe that posts for real unless the person asked for that in words and named the platform.

A run's status is `running`, `waiting` (parked on a wait step), `done`, `failed` or `cancelled`. A step is `pending`, `running`, `done`, `failed` or `skipped`.

## Reading a failed run

1. `run_get`: find the step with status `failed`. Its `error` is one plain sentence.
2. A step skipped with an empty error was skipped on purpose by its `when` field. A step skipped with an error was blocked because an earlier step failed or the server restarted.
3. A publish step lists each platform with its state and the reason. Read that line, not only the step.
4. A step with `on_fail` of `continue` lets later steps run, but the run still ends `failed`, so a failed platform is never hidden.
5. After a server restart, a run that was mid-step is marked failed with a sentence saying so, and a waiting run goes on waiting.
6. Tell the person: which recipe, which step, what the sentence says, and the one thing to do. There is no tool to retry or cancel a step. The person does that in the app, or starts the recipe again with `recipe_run`. Do not start it again before you have read the error, for a publish step may already have posted.

## Owner only: changing recipes

Both tools need an owner token and an outside-agent setting of Allowed.

- `recipe_set_enabled` with `id` and `enabled`. Turning on a recipe with an empty required field (for example `hook_id` in the review webhook recipe) is refused with a sentence naming the step.
- `recipe_save` with `name` (and the rest) makes a new recipe, off unless `enabled` is true. With `id` and `rev` it changes one; fields you leave out keep their value. A stale `rev` is refused: read again. A recipe that is off may be saved with a required field still empty; it is checked in full when it is turned on.
- `recipe_delete` (owner only) with `id`: deletes a recipe the person made, with its run history. It cannot be undone, so ask first. A built-in recipe is turned off instead, and the result says so.

Only change a recipe the person asked you to change, and show the graph first.

### The graph shape

```
{
  "trigger": {},                      options for the trigger; hook.received takes hook_id, hook_kind, event
  "if": {},                           all must hold: app_id, series, status, has_platform, has_video, trigger.KEY
  "steps": [
    { "id": "render", "kind": "render", "name": "...", "with": {}, "needs": [], "on_fail": "stop" }
  ]
}
```

- `id`: letters, digits, `-` or `_`, up to 40. `needs`: ids of steps that must finish first. `on_fail`: `stop` (default), `continue`, or `retry:N` with N from 1 to 5.
- Step kinds: `render`, `publish`, `webhook`, `set_status`, `wait_hook`, `wait_minutes`, `request_review`, `export_review`, `draft_post`, `note`. Read `recipe_step_kinds` for the fields of each; every kind also takes `with.when`.
- Placeholders in any `with` value: `{{post.title}}` and the other post fields, `{{trigger.KEY}}`, `{{steps.ID.KEY}}` (KEY is an output key; the step must be one it needs), `{{run.id}}`, `{{recipe.name}}`.
- A recipe never starts itself in a loop: a recipe already in the chain of a run is refused, and a chain of 5 refuses everything.

### Worked example

A manual recipe that renders every size, prepares every platform without posting, then writes a note. Taken from the built-in dry run:

```
{
  "name": "Check before posting",
  "trigger_kind": "manual",
  "graph": {
    "trigger": {},
    "if": {},
    "steps": [
      { "id": "render", "kind": "render", "name": "Render every size", "with": {}, "needs": [] },
      { "id": "publish", "kind": "publish", "name": "Prepare every platform", "with": { "platforms": "all", "dry_run": "yes" }, "needs": ["render"], "on_fail": "continue" },
      { "id": "say", "kind": "note", "name": "Say what happened", "with": { "text": "{{steps.publish.platforms}}: dry run finished for {{post.title}}" }, "needs": ["publish"] }
    ]
  }
}
```

Pass it to `recipe_save`, read it back with `recipe_get`, then try it with `recipe_run` and `post_id`. The step kind names and fields come from `recipe_step_kinds`; if that list disagrees with this page, trust the tool.

## Hooks

- `hooks_list`: outgoing and incoming hooks. It never shows a secret, only whether one is set.
- `hook_send_test` (owner only) with `hook_id` and an optional `event` (default `hook.test`): sends one signed test call to an outgoing hook. Say which hook you are about to call.

- `hook_create` (owner only) with `name`, `url` and `events` (names from the list below, or `["*"]`): adds an outgoing hook. The result carries the signing secret once. Give it to the person in your reply and keep it nowhere else. A private or local address is refused unless the person allowed it in Settings, Publishing.

What an agent cannot do: edit, delete or turn hooks on or off; add an incoming hook; read a hook's secret later or set one; redeliver a delivery. Those are done by the owner in the app. If the person asks, tell them where, and do not look for a secret in any result.

Nine events can go out through a hook: `post.created`, `post.status`, `review.requested`, `review.decided`, `render.ready`, `publication.done`, `publication.failed`, `run.finished` and `hook.received`. Dry runs send no publication events.

## When a tool answers with an error sentence

- Only an owner can do this: say so and ask the owner. Do not try another route.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
- A graph refused as bad: the sentence names the step. Fix that step only.
- "That part of FormSocial is not available in this build": say which tool failed and carry on with other work.
