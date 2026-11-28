---
name: review
description: "Runs review on FormSocial posts: asks a person to review, records the decision, reads and writes comments, and builds the one-file Markdown export. Use when the person wants a post checked, approved or sent back, comments added or resolved, a review queue read, or a file to send for outside review."
---

# Review

## When to use

A post is ready for another person to look at, or the person wants to know what a reviewer said. A review is one request from one person to one reviewer about one post, with a state: open, approved, changes_requested or withdrawn.

## Tools in order

Asking for review:

1. `post_get`: the post must be a draft or already in review, with its variants written.
2. `review_request` with `post_id`, `reviewer_id` (found with `people_list`, see below) and an optional `note` saying what to look at. The post moves to in_review.

Reading what is waiting:

3. `reviews_queue`: open requests for a reviewer. With no `reviewer_id` it is the queue of the person the token acts for.
4. `comments_list` with `post_id`: every comment, with its target and whether it is resolved.

Deciding (only for the named reviewer, an owner, or the requester when withdrawing):

5. `review_decide` with `review_id`, `state` (approved, changes_requested or withdrawn) and a `note`. Approved lets the post move on to approved; changes_requested sends it back to draft.

Commenting:

6. `comment_add` with `post_id`, `body` and, to point at one part, `target_kind` (post, variant, beat, take or render) and `target_id`. To answer a comment give its id as `parent_id`.
7. `comment_resolve` with `id`; send `resolved` false to reopen.

Sending it out:

8. `review_export` with `post_ids`: returns all the posts as one Markdown text in `structuredContent.markdown` (captions, platform texts, scripts with their takes, review state, comments). It is read-only. Give the Markdown to the person as one file or one block; do not split it.

## The reviewer id

The reviewer is a user id. Call `people_list` to find it: it returns the id, name, display name and role of each person. Match the name the person gave you against name or display name and use that id. If two people match, or none does, ask the person which one they mean. Do not invent an id. The ids in `reviews_queue` and `comments_list` are the same ids.

## What a good result looks like

- The note on a request says what to look at, in a sentence or two ("Check the 9x16 voice-over timing and the X text").
- A decision carries a reason when it is changes_requested.
- Comments are on the part they are about (a beat, a variant), not all on the post.
- After a decision, `post_get` shows the status you expected, and you said so.
- The export opens as plain Markdown with one section per post.

## When a tool answers with an error sentence

- The post is not a draft or in review: the sentence says so; move it with `post_set_status` only if the person agrees, then ask again.
- Already an open review for that reviewer: use the one that exists.
- Not allowed to decide: only the named reviewer or an owner can; tell the person who can.
- Empty comment (`empty_comment`) or wrong target (`bad_target`): write the comment, and use one of the five target kinds.
- A reply to a comment on another post (`bad_parent`): use a comment from this post.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
