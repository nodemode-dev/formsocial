# Posts and Review

A post is the idea: title, caption, app, series, status and publish time. A platform text (a variant) is the wording for one platform, with an optional link and a video or picture. One post can carry several texts for the same platform if each has its own label.

## Layout

| Path | What lives there |
|---|---|
| `internal/post/` | posts, platform texts, the status flow, platform limits and text counting |
| `internal/post/platforms.go` | the eight platforms: text limit, link cost, video shapes |
| `internal/review/` | review requests, decisions, comments and the one-file export |
| `internal/importer/` | the three owner-only imports: a posts folder, voice-over scripts and an X post kit |
| `web/src/views/posts/` | the library, editor, texts, clips |
| `web/src/views/review/` | the review screen |

## Statuses

A post moves draft, in review, approved, scheduled, published or archived. Allowed moves: draft to in review or archived; in review to approved, draft or archived; approved to scheduled, draft or archived; scheduled to published, approved or archived; published to archived; archived to draft. Scheduling needs a publish time in the future. A text has its own status: draft, ready, published or failed.

## Limits as FormSocial counts them

| Platform | Limit | How it counts |
|---|---|---|
| X | 280 | a link counts 23; emoji and most CJK count 2 |
| Bluesky | 300 | graphemes |
| Threads | 500 | characters; an emoji counts as its byte length |
| Instagram | 2200 | characters |
| TikTok | 2200 | UTF-16 units |
| YouTube | 5000 | UTF-8 bytes of the description; the title limit is 100 |
| Reddit | 40000 | characters; the title limit is 300 |
| Discord | 2000 | characters |

Discord's 2000 and Reddit's 300-character title come from the platforms' own pages; Reddit's own pages do not state a limit for a text post body, so 40000 is not confirmed. Titles for YouTube and Reddit live in the post's title.

## Review

A review is one request from one person to one reviewer about one post, with a state: open, approved, changes requested or withdrawn. Asking moves the post to in review. Approving lets it move to approved; changes requested sends it back to draft. Only the named reviewer or an owner can decide; the requester can withdraw. Comments can point at the post, a platform text, a beat, a take or a render, can be replied to and can be resolved. The review export builds one Markdown text of the posts, with captions, platform texts, scripts and takes, review state and comments, to send for outside review.

## The contract

1. Change a post or a text only with the `rev` you read. A stale `rev` is refused with 409 `stale`; read again and redo the change.
2. A status move that is not in the table above is refused with the allowed next states.
3. Counts always come from `post_measure` or the platform table, never from your own arithmetic.

## Related

[[Voice-over-and-Render]] · [[Publishing]] · [[Agents-and-MCP]]
