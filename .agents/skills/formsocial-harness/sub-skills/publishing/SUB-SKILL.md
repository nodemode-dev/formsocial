---
name: publishing
description: "Publishes FormSocial posts to X, YouTube, Instagram, Threads, TikTok, Reddit, Discord and Bluesky: reads the connectors, plans what would go where, runs a dry run, makes a real post only when the person asks for one, and reads the result. Use when the person wants to post, publish, try a post without posting, check an account, or understand a pending, hand-off or failed result."
---

# Publishing

## When to use

The person wants a post, or one platform text of a post, to go out; wants to see what would happen first; or asks what a publication result means. Publishing is the only thing in FormSocial that reaches the public, so this sub-skill is strict about order.

## The safe order, every time

1. `connectors_list` and `links_status`, once per session. The first says how each platform posts and what it needs; the second says whether FormSocial has a public https address (Instagram and Threads need one for any picture or video).
2. `post_get`: the post must be `approved` or `scheduled` for a real post. A text whose own status is still a draft is not ready: do not publish it. Say so and ask the person to mark it ready.
3. `publish_plan` with `post_id`. It posts nothing. It shows, for each platform text: the connector, the account it would use, the file it would send, the count against the limit, and every problem.
4. Tell the person, in plain words, what would go where and every problem the plan lists. Do not go on while a blocking problem stands.
5. Dry run first: `publish_variant` (one text) or `publish_post` (every text marked ready) with `dry_run` left out. Both tools default to a dry run. They return a job; call `job_wait`. A dry run does the checks and, for some platforms, a sign-in, but sends nothing public.
6. A real post only when the person has asked for a real post in words, in this conversation, and named the platform ("post it to Discord"). Then call again with `dry_run` set to `false`. A general "go ahead" or an earlier session's yes is not enough. Never turn a dry run into a real post on your own.
7. `publications_list` with `post_id` to confirm. Read the newest entry for each platform. Report the link (`remote_url`) when there is one.

If `publish.dry_run` is on in Settings, every publish is a dry run whatever you pass. Say so if a real post comes back as a dry run.

## What each result means

| State | Meaning | What to do |
| --- | --- | --- |
| `published` | The platform took it. `remote_url` is the link when the platform gave one. | Report the link. Do nothing else. |
| `pending` | The platform has the post and is still working on it (Instagram and Threads process video after upload). | Do not publish again. Wait a minute or two, then read `publication_get` with the publication id. If it stays pending, tell the person to look at the account on the platform. The Instagram connector says a later check will finish the post; no step in the publishing service that does this was found, so say that it is unconfirmed. |
| `handoff` | FormSocial cannot post for the person (X compose, TikTok). The publication holds `open_url`, `copy_text`, an `asset_id` and `steps`. | Give the person the steps exactly, the text to copy, and the file to download. They finish by hand on the platform. FormSocial does not know when they have. |
| `failed` | The platform or FormSocial refused. `error` is one plain sentence. | Read the sentence, tell the person in the same words, do the one thing it says. |
| `queued`, `running` | Still on its way. | `job_wait`, then read again. |

A dry run shows up as `published` with a note saying nothing was posted, and with `dry_run` true. Do not report it as a post.

## Rules

- Never publish twice to fix a failure without reading the error first. A second real post can duplicate a post that actually went out. `publications_list` shows what already happened.
- An expired or failed account needs the person: they connect it again under Accounts. You cannot do that. `account_check` (owner only) rechecks an account after they have.
- A text that is already published is refused. The person must make a new platform text to post again.
- Real posts count against platform limits and, on X's API mode, cost money per post. Say so when it applies.
- Never invent a link. Only the `remote_url` of a publication is real.
- Never print or ask for a credential. Accounts and their secrets are the owner's, set up in the app.
- Outside-agent refusals: follow `sub-skills/connect-server/SUB-SKILL.md`.

## The eight platforms

From the connectors in FormSocial 0.3.0. Nothing has been run against a real platform yet; every connector was tried only against a stand-in server. The connector's own `connectors_list` text is the authority.

| Platform | How posting works | Needs | Main limits and open questions |
| --- | --- | --- | --- |
| X | Two modes by account setting. Compose (default, free): hand-off to X's post box. API: uploads and posts. | API mode: an X app with OAuth 2.0, a connected account, credits at X | 280 characters, a link counts 23. 4x5, 9x16, 16x9. API costs per post (unconfirmed price source: one page). Compose link form `intent/tweet` is the documented one. |
| YouTube | API upload with Google sign-in. Private unless the account's privacy says otherwise. | A Google Cloud OAuth client, consent screen not left in Testing, a video | Video only. 9x16 (Shorts) and 16x9. Description 5000, title 100. Default quota 100 uploads a day for the project. Watch link forms unconfirmed. |
| Instagram | API. FormSocial gives Instagram a link and Instagram fetches the file. | A professional account, a pasted 60-day token, `FORMSOCIAL_PUBLIC_URL` as https, a picture or video | 2200 characters. 9x16 video (Reel) or 4x5 JPEG. No text-only posts. FormSocial plans for 50 posts a day. Whether Live mode needs App Review is unconfirmed. Result may be `pending`. |
| Threads | API. Media is fetched from FormSocial's link. | A Threads app with the Tester role, a hand-made 60-day token, a public https address for media (not for text) | 500 characters. 4x5, 9x16. 250 posts a day. Whether Tester posts from an unpublished app are public is unconfirmed. Result may be `pending`. |
| TikTok | Hand-off only. FormSocial prepares caption and video; the person uploads on TikTok. | A 9x16 video | 2200 characters. The upload page address is unconfirmed. |
| Reddit | API with a script app. Text or link posts only. | App id and secret, username and password, subreddit (needed, no default), flair if the subreddit asks | No picture or video upload. Title 300; the 40000 body limit is not confirmed. Whether Reddit needs approval for this use is unconfirmed. |
| Discord | API through a channel webhook. | A webhook address | 2000 characters. Files up to 20 MiB. Cannot ping everyone, here, roles or people. Forum channels not supported. Whether an MP4 plays inline is unconfirmed. |
| Bluesky | API with an app password. | A handle and an app password (never the main password) | 300 characters. Pictures up to 2 MB. The video path has the most unconfirmed details. |

## What a good result looks like

- The person saw the plan and the problems before anything ran.
- A dry run came before any real post, and a real post happened only on a clear request naming the platform.
- `publications_list` shows the state you expected and you reported it in plain words with the link.
- No platform was posted to twice.
