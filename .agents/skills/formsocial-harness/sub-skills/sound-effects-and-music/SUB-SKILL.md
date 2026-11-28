---
name: sound-effects-and-music
description: "Makes and chooses sound effect and music takes for a FormSocial post with the owner's ElevenLabs credits. Use when the person asks for a whoosh, a hit, an ambience, a music bed or a loop under a post's video, or wants one of those takes chosen or rejected."
---

# Sound effects and music

## When to use

The post needs a sound that is not speech. Both generators spend credits from the owner's ElevenLabs account. Voice-over has its own sub-skill (`sub-skills/voice-over/SUB-SKILL.md`).

## Tools in order

1. `elevenlabs_status`: key set, credits left, and whether the plan allows music. FormSocial refuses music on a plan that does not include it.
2. `post_get` and, for the length, `asset_get` on the clip the sound goes under (its `duration_ms`).
3. `takes_list` with `post_id` and `kind` sfx or music: see what already exists. Reuse a chosen take before you make another.
4. Say what you will make and that it spends credits. A sound effect or a music bed has no character count to quote, so say what it is and how long, and report the credits left afterward. Wait for a yes.
5. `voice_generate_sfx` with `post_id`, `text` (a description of the sound) and, if needed, `duration_seconds`, `prompt_influence`, `loop`.
6. `voice_generate_music` with `post_id`, `prompt` (a description of the music) and, if needed, `length_ms`, `instrumental`, `seed`.
7. `job_wait`, then `takes_list` to find the new take.
8. `take_choose` for the one to use, `take_reject` for one to drop.

## Arguments that matter

| Tool | Argument | Rule |
| --- | --- | --- |
| sfx | `text` | Describe the sound, not the video: "a short soft whoosh, then a click". Required. |
| sfx | `duration_seconds` | 0 lets the model decide; otherwise 0.5 to 30. |
| sfx | `prompt_influence` | 0 to 1; higher follows the words more closely. |
| sfx | `loop` | True for a sound meant to repeat under the video. |
| music | `prompt` | Required, at most 4100 characters. |
| music | `length_ms` | 0 lets the model decide; otherwise 3000 to 300000 (five minutes). Match the clip length from `asset_get`. |
| music | `instrumental` | Set true under a voice-over so there are no sung words. |
| music | `seed` | Optional; the same seed and prompt aim at the same result. |

## Choosing

Choosing a sfx or music take un-chooses the other chosen takes of the same post and kind, so the mix has one chosen music bed and one chosen sound effect. If a post needs a second sound effect, its take can still be added as a layer with `mix_save`, because layers name takes by id (see `sub-skills/mix-and-render/SUB-SKILL.md`).

## What a good result looks like

- At most one generation per sound until the person asks for another.
- The chosen take's `duration_ms` is about the clip length for music, or the right short length for an effect.
- You stated the credits left from `elevenlabs_status` afterward.

## When a tool answers with an error sentence

- Music not allowed (`music_not_allowed`, `music_needs_paid_plan`): the plan has no music. Say so; do not try to get around it.
- Words missing (`text_needed`, `prompt_needed`) or too long (`prompt_long`): fix the words and call once.
- Bad length or duration (`bad_length`, `bad_duration`, `bad_influence`): use the ranges in the table.
- No key or not enough credits: stop and ask, as in `sub-skills/voice-over/SUB-SKILL.md`.
- A failed take: read its `error`, report it, do not retry in a loop.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
