# Tool reference

All 69 tools of the formsocial MCP server, in two groups. An argument in square brackets is required. Read-only tools change nothing and work for every token. Write tools may be refused for a token made in Settings, Agents unless the person chose Allowed there. The three import tools, `account_check`, `recipe_save`, `recipe_set_enabled`, `recipe_delete`, `hook_send_test` and `hook_create` also need the owner.

Contents: read-only tools, write tools.

## Read-only tools (34)

| Tool | Arguments | What it does | Sub-skill |
| --- | --- | --- | --- |
| `apps_list` | none | The apps posts are written about. | posts-and-variants |
| `posts_list` | status, app_id, series, query, limit (default 50, max 200), after | Posts, newest first, filtered. | posts-and-variants |
| `post_get` | [id] | One post with its variants and assets, and its rev. | posts-and-variants |
| `platforms_list` | none | Platforms with text limit, link cost, video shapes, posting mode. | posts-and-variants |
| `post_measure` | [platform], [body], link | Counts a text as the platform does; returns count, limit, fits. | posts-and-variants |
| `scripts_list` | post_id | Scripts with beats, for one post or all. | voice-over |
| `script_get` | [id] | One script with its beats and rev. | voice-over |
| `takes_list` | script_id, post_id, kind (voice, sfx, music) | Generated audio takes. | voice-over |
| `voices_list` | search, refresh | ElevenLabs voices, filtered by words in the name. | voice-over |
| `models_list` | none | ElevenLabs models and their limits. | voice-over |
| `elevenlabs_status` | none | Whether a key is set; plan and credits left. | voice-over |
| `renders_list` | [post_id] | A post's renders. | mix-and-render |
| `mix_get` | [post_id] | A post's mix and its rev. | mix-and-render |
| `reviews_queue` | reviewer_id (default: caller) | Open review requests for a reviewer. | review |
| `comments_list` | [post_id] | Comments on a post and its parts. | review |
| `job_get` | [id] | One job's state, with its result parsed when it is JSON. | all sub-skills |
| `job_wait` | [id], timeout_seconds (1 to 120, default 60) | Polls a job every 0.5 s until it ends or the timeout passes. | all sub-skills |
| `assets_list` | kind (video, image, audio), limit, after | Library media, newest first. | posts-and-variants |
| `asset_get` | [id] | One asset's facts. | posts-and-variants |
| `review_export` | [post_ids] | The posts as one Markdown text, in `structuredContent.markdown`. | review |
| `accounts_list` | none | Connected social accounts, no secrets. | posts-and-variants |
| `dictionary_get` | none | Pronunciation rules. | voice-over |
| `connectors_list` | none | Each platform's connector: mode, sizes, media needs, public address need, credential fields, setup text, unverified notes. | publishing |
| `publish_plan` | [post_id] | The plan the Publish screen shows. Per platform text: connector, the account and file it would use, count and limit, `ready`, and each problem in words. Posts nothing. | publishing |
| `publications_list` | [post_id] | A post's publish attempts. | publishing |
| `publication_get` | [id] | One publication with its link, error and hand-off steps. | publishing |
| `links_status` | none | Whether a public https address is set. | publishing |
| `recipes_list` | none | Recipes. | recipes-and-hooks |
| `recipe_get` | [id] | One recipe with its graph and rev. | recipes-and-hooks |
| `recipe_step_kinds` | none | The step kinds a recipe can use. | recipes-and-hooks |
| `runs_list` | recipe_id, post_id, limit | Recent runs. | recipes-and-hooks |
| `run_get` | [id] | One run with its steps. | recipes-and-hooks |
| `hooks_list` | none | Outgoing and incoming hooks; never a secret. | recipes-and-hooks |
| `people_list` | none | id, name, display name and role of each person. | review |

## Write tools (33)

| Tool | Arguments | What it does | Sub-skill |
| --- | --- | --- | --- |
| `post_create` | [title], app_id, series, caption, publish_at | New draft post. | posts-and-variants |
| `post_update` | [id], [rev], app_id, series, title, caption, publish_at | Changes the given fields; stale rev is refused. | posts-and-variants |
| `post_set_status` | [id], [status] | Moves a post to another status. | posts-and-variants |
| `variant_save` | [post_id], id, rev, platform, label, body, link, asset_id, position | Creates a platform text, or changes the given fields of one (needs id and rev). | posts-and-variants |
| `variant_delete` | [id] | Deletes one platform text. Destructive. | posts-and-variants |
| `post_attach_asset` | [post_id], [asset_id], role (clip, still, cover; default clip), position | Attaches library media to a post. | posts-and-variants |
| `script_save` | id, rev, post_id, number, title, length_ms, full_read, voice_id, model_id, status, beats | Creates a script (needs post_id) or changes the given fields (needs id and rev); beats, if given, replaces all beats, keeping beats whose id is given. | voice-over |
| `beat_save` | id, script_id, position, start_ms, end_ms, on_screen, line | Adds a beat (needs script_id) or changes the given fields of one. | voice-over |
| `voice_generate_beat` | [beat_id], voice_id, model_id, settings, fit, seed | Job: speaks one beat into a new take. Spends ElevenLabs credits. | voice-over |
| `voice_generate_script` | [script_id], voice_id, model_id, settings, fit, seed | Job: speaks every beat of a script. Spends ElevenLabs credits. | voice-over |
| `voice_generate_sfx` | [post_id], [text], duration_seconds, prompt_influence, loop | Job: makes a sound effect take. Spends ElevenLabs credits. | sound-effects-and-music |
| `voice_generate_music` | [post_id], [prompt], length_ms, instrumental, seed | Job: makes a music take. Spends ElevenLabs credits. | sound-effects-and-music |
| `take_choose` | [take_id] | Makes a take the chosen one. | voice-over |
| `take_reject` | [take_id] | Marks a take rejected. | voice-over |
| `mix_save` | [post_id], [rev], script_id, layers, duck_db, target_lufs, peak_db | Changes the given fields of a post's mix; layers replaces all layers. | mix-and-render |
| `render_post` | [post_id] | Jobs: one render per video clip of the post. | mix-and-render |
| `render_asset` | [post_id], [source_asset_id] | Job: renders one video. | mix-and-render |
| `review_request` | [post_id], [reviewer_id], note | Asks a person to review a post. | review |
| `review_decide` | [review_id], [state] (approved, changes_requested, withdrawn), note | Decides a review. | review |
| `comment_add` | [post_id], [body], target_kind (default post), target_id, parent_id | Adds a comment; the author is the caller. | review |
| `comment_resolve` | [id], resolved (default true) | Resolves or reopens a comment. | review |
| `dictionary_set` | [rules] | Replaces every pronunciation rule. Destructive. | voice-over |
| `import_vo_scripts` | [path] | Owner only. Imports a voice-over scripts Markdown file on the server. | import-formai |
| `import_social_folder` | [path] | Owner only. Imports a folder of social media on the server. | import-formai |
| `import_post_kit` | [path] | Owner only. Imports a post kit HTML file on the server. | import-formai |
| `fmc_export` | [post_id], [source_asset_id] | Writes a FormCut project file; returns its server path. | mix-and-render |
| `publish_variant` | [variant_id], account_id, asset_id, dry_run | Job: publishes one platform text. `dry_run` is true unless you pass false; false posts publicly to a real account. | publishing |
| `publish_post` | [post_id], dry_run | One job per platform text marked ready. `dry_run` is true unless you pass false. | publishing |
| `account_check` | [account_id] | Owner only. Checks an account's sign-in with the platform. | publishing |
| `recipe_run` | [recipe_id], post_id, payload | Starts a run by hand. Works on a recipe that is off. | recipes-and-hooks |
| `recipe_save` | id, rev, name, description, trigger_kind, graph, enabled | Owner only. Creates a recipe (needs name) or changes one (needs id and rev); omitted fields keep their value. | recipes-and-hooks |
| `recipe_set_enabled` | [id], [enabled] | Owner only. Turns a recipe on or off. | recipes-and-hooks |
| `recipe_delete` | [id] | Owner only. Deletes a recipe the person made, with its run history. A built-in recipe is turned off instead. Cannot be undone. | recipes-and-hooks |
| `hook_send_test` | [hook_id], event (default hook.test) | Owner only. Sends one signed test call to an outgoing hook. | recipes-and-hooks |
| `hook_create` | [name], [url], [events] | Owner only. Adds an outgoing hook and returns its secret once. Give the secret to the person and keep it nowhere else. | recipes-and-hooks |

## Notes

- `job_get` and `job_wait` read a job that a generator or a render started. `job_wait` waits up to 120 seconds and may be called again.
- The four generators `voice_generate_beat`, `voice_generate_script`, `voice_generate_sfx` and `voice_generate_music` spend the owner's ElevenLabs credits.
- `publish_variant` and `publish_post` post for real only with `dry_run` set to false. Read `sub-skills/publishing/SUB-SKILL.md` first.
- `dictionary_set` and `variant_delete` are destructive: they replace or remove what was there.
- Unknown arguments are refused with a sentence, so spell argument names exactly as above.
