---
name: import-formai
description: "Loads the FormAI demo set into FormSocial with the three owner-only import tools and checks the counts. Use when the person asks to import the FormAI posts, the voice-over scripts file, the social media folder or the X post kit, or to check that the demo data is complete."
---

# Import the FormAI demo set

## When to use

A fresh FormSocial needs the FormAI demo data: the folder of social media, the voice-over scripts and the X post kit. Importing is owner only: the token must belong to the owner, whatever its kind. Imports read files on the server's own disk; the person gives you the paths.

## Tools in order

Run them in this order, because each one finds what the one before it made:

1. `import_social_folder` with `path`: the folder of social media (for example the one named 1-SOCIAL-POSTS). Makes the apps and posts and reads the clips and images into the library, attaching them to their posts.
2. `import_vo_scripts` with `path`: the voice-over scripts Markdown file. Makes the scripts and beats and links each script to its post.
3. `import_post_kit` with `path`: the X post kit HTML file. Makes the X platform texts.

Between them, and at the end, check with `posts_list`, `scripts_list`, `apps_list`, `assets_list` (`kind` video) and `post_get` on one post.

## Expected counts on the real data

| After | Expect |
| --- | --- |
| `import_social_folder` | 23 apps, 41 posts, 85 video clips plus 11 images (96 distinct files; 6 covers are attached to two posts each), nothing skipped, one warning (the loop post has no caption) |
| `import_vo_scripts` | 41 scripts, 236 beats, every script linked to a post, nothing skipped, one warning (a music-only cell with no voice-over) |
| `import_post_kit` | 143 X posts (platform texts) on 23 posts, nothing skipped, 23 warnings (one post per app has no link slot) |

The warnings are normal. Each tool answers with a report of what was added, what was skipped and the warnings; show the person the numbers.

## Running it twice is safe

A second run changes nothing in the counts: posts are found again by series and title, files by name, beats by position so chosen takes survive. One thing is overwritten: edits made in the app to imported scripts (titles, times, lines) are replaced by what the file says. Say so before re-importing scripts that someone has edited.

## What a good result looks like

- The counts match the table, or you told the person which one differs and by how much.
- `post_get` on one imported post shows its clips, its X texts, and (through `scripts_list` with `post_id`) its script.
- No import was repeated needlessly.

## When a tool answers with an error sentence

- Owner only: the token is not an owner's. Ask the owner to make one in Settings, Agents, or to run the import.
- The path cannot be read: the person gave a path that is not on the server's computer or not readable. Ask for the right one; do not search the disk.
- "That part of FormSocial is not available in this build": the importer is not wired in; say so and stop.
- Counts lower than expected after the first tool: do not run the next one; report which folder or file came in short.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
