---
name: posts-and-variants
description: "Creates and edits FormSocial posts and their per-platform texts within each platform's limit. Use when the person wants a new post, a caption or text for X, Instagram, Threads, Bluesky, TikTok, YouTube, Reddit or Discord, a character count, a rewrite to fit, attached clips or a status change."
---

# Posts and per-platform texts

## When to use

Any request to write, change, count or move a post. A post is the idea (title, caption, app, series, status). A variant is the text for one platform, with an optional link and a video or image.

## Tools in order

1. `apps_list`: find the app id the post is about. Posts take an `app_id`, not a name.
2. `posts_list` with `query` or `series`: look for the post before you make a new one. Make a new one only if none matches.
3. `post_create` with `title` (required), then `app_id`, `series`, `caption`, `publish_at`. It starts as `draft`.
4. `post_get`: read the post with its variants, attached assets and `rev`.
5. `platforms_list`: read each platform's text limit, link cost, video shapes and posting mode.
6. `post_measure` with `platform`, `body` and `link`: count a draft text the way the platform does. It returns `count`, `limit` and `fits`.
7. `variant_save` with `post_id`, `platform`, `label`, `body`, `link`. To change one, send its `id` and `rev` and only the fields that change.
8. `post_attach_asset` with `post_id`, `asset_id` and `role` (`clip`, `still` or `cover`). Find the asset with `assets_list` or `asset_get`.
9. `post_update` (with `id` and `rev`) for title, caption, app, series or publish time.
10. `post_set_status` to move the post along.
11. `variant_delete` only when the person asks; it cannot be undone.

## Limits, as FormSocial counts them

Always trust `post_measure` and `platforms_list` over this table; they are the app's own numbers.

| Platform | Text limit | How it counts | Video shapes |
| --- | --- | --- | --- |
| X | 280 | Every link counts 23. Emoji and most CJK count 2. | 4x5, 9x16, 16x9 |
| Bluesky | 300 | Graphemes (what a person sees as one character) | 4x5, 9x16, 16x9 |
| Threads | 500 | Characters; an emoji counts as its byte length | 4x5, 9x16 |
| Instagram | 2200 | Characters | 4x5, 9x16 |
| TikTok | 2200 | UTF-16 units | 9x16 |
| YouTube | 5000 | UTF-8 bytes of the description; the title has its own limit of 100 | 9x16, 16x9 |
| Reddit | 40000 | Characters; the title limit is 300 | 16x9, 4x5 |
| Discord | 2000 | Characters | 4x5, 9x16, 16x9 |

The Reddit and Discord numbers are not confirmed against the platforms. YouTube and Reddit titles live in the post's title, because a variant has no title.

## Several texts for one platform

A post may have several variants for the same platform. Each needs its own `label`; the same platform and label twice is refused. Use labels such as `short` and `long` or `launch` and `reply`.

## Status flow

draft goes to in_review or archived. in_review goes to approved, draft or archived. approved goes to scheduled, draft or archived. scheduled goes to published, approved or archived. published goes to archived. archived goes to draft. Scheduling needs a `publish_at` later than now. Moving to the status the post is already in is refused. For in_review, prefer `review_request` (see the review sub-skill), which asks a person and moves the post.

## What a good result looks like

- Each variant's `count` is at or under its `limit`, checked with `post_measure` before you saved.
- A link is in `link`, not pasted into the body, unless the body must contain it; the app counts it once either way.
- The right clips are attached, one per shape the platforms need.
- You read the post back with `post_get` and listed what each variant says and how full it is.

## When a tool answers with an error sentence

- Stale rev ("someone else changed this"): `post_get`, then send the new `rev`.
- Unknown app or platform: call `apps_list` or `platforms_list` and use an id from there.
- Same label twice: pick another label.
- A status move that is not allowed: the sentence lists the allowed next states; choose one or ask.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
- A text over the limit: shorten it yourself, measure again, then save. Do not save an over-limit text to see what happens.
