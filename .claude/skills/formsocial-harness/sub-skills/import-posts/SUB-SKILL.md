---
name: import-posts
description: "Loads existing posts into FormSocial from files with the three owner-only import tools and checks the counts. Use when the person asks to import a folder of social posts and clips, a voice-over scripts Markdown file or an X post kit, or to check that an import is complete."
---

# Import posts, scripts and a post kit

## When to use

The person already has posts outside FormSocial: a folder of post folders with clips and caption files, a Markdown file of timed voice-over scripts, or an X post kit (an HTML file with a `var APPS = [...]` list). Importing is owner only: the token must belong to the owner, whatever its kind. Imports read files on the server's own disk; the person gives you the paths.

## Tools in order

Run them in this order, because each one finds what the one before it made:

1. `import_social_folder` with `path`: the folder of social media. Makes the apps and posts and reads the clips and images into the library, attaching them to their posts.
2. `import_vo_scripts` with `path`: the voice-over scripts Markdown file. Makes the scripts and beats and links each script to its post.
3. `import_post_kit` with `path`: the X post kit HTML file. Makes the X platform texts. A text's `{url}` becomes its link only when its app in the kit has a `url`; otherwise the report warns that it has no link.

Between them, and at the end, check with `posts_list`, `scripts_list`, `apps_list`, `assets_list` (`kind` video) and `post_get` on one post.

## Checking the counts

Each tool answers with a report of what was added, what was skipped and the warnings. Before the import, ask the person roughly how many posts, clips and scripts they expect; after it, show them the report's numbers beside that. A skipped item always needs a sentence about why; warnings (a post with no caption, a text with no link) are often normal, so read each one out rather than treating it as a failure.

## Running it twice is safe

A second run changes nothing in the counts: posts are found again by series and title, files by name, beats by position so chosen takes survive. One thing is overwritten: edits made in the app to imported scripts (titles, times, lines) are replaced by what the file says. Say so before re-importing scripts that someone has edited.

## What a good result looks like

- The counts match what the person expected, or you told them which one differs and by how much.
- `post_get` on one imported post shows its clips, its X texts, and (through `scripts_list` with `post_id`) its script.
- No import was repeated needlessly.

## When a tool answers with an error sentence

- Owner only: the token is not an owner's. Ask the owner to make one in Settings, Agents, or to run the import.
- The path cannot be read: the person gave a path that is not on the server's computer or not readable. Ask for the right one; do not search the disk.
- "That part of FormSocial is not available in this build": the importer is not wired in; say so and stop.
- Counts lower than expected after the first tool: do not run the next one; report which folder or file came in short.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
