---
name: voice-over
description: "Makes and chooses FormSocial voice-over takes for timed script beats with the owner's ElevenLabs credits. Use when the person asks to voice a script or beat, a line runs past its window, they want to pick or reject a take, change a voice, or fix how a brand name is spoken."
---

# Voice-over

## When to use

A script has beats (timed lines) and the person wants them spoken, re-spoken, fitted to their windows, or chosen. Generation spends the owner's ElevenLabs credits, so this sub-skill is as much about restraint as about method.

## Words to know

- **Script**: one per post (or more), with a `length_ms`, a `voice_id`, a `model_id`, a `status` (proposed, approved, voiced, rendered) and beats.
- **Beat**: `start_ms`, `end_ms`, `on_screen` (what is shown), `line` (what is spoken). A line of "(no VO)" or an empty line is a silent beat and is skipped.
- **Window**: `end_ms` minus `start_ms`. A spoken line should end inside it.
- **Take**: one generated audio file. A voice take has `duration_ms`, `window_ms` and `overrun_ms` (how far it runs past the window; zero or less is a fit) and a status: ready, chosen, rejected or failed.

## Tools in order

1. `elevenlabs_status`: is a key set, how many credits are left, may music run. If no key is set, stop and tell the person to add it in Settings.
2. `script_get`: read the beats and the script's `voice_id`, `model_id` and `rev`. Check that beats do not overlap (touching is fine) and none ends after `length_ms`.
3. `dictionary_get`: read the pronunciation rules before speaking anything with a brand name in it.
4. `voices_list` (with `search`) and `models_list`: only if the script has no voice or the person wants another. `models_list` says which models `can_set_speed`.
5. Tell the person the estimate (next section) and wait for a yes when it is more than one beat.
6. `voice_generate_beat` for one beat first, as a trial, then `voice_generate_script` for the rest. Pass `fit: true` so lines that run long are re-read faster.
7. `job_wait` with the job id.
8. `takes_list` with `script_id` and `kind` voice: read each take's `overrun_ms` and `status`.
9. `take_choose` for the take a beat should use; `take_reject` for one that must not be used. Rejecting keeps the audio.
10. `script_get` again to confirm each beat points at a chosen take and the script status is `voiced`.

## Estimate the characters first

Add up the number of characters in every non-empty `line` you are about to speak. That count is the estimate; ElevenLabs bills speech in credits and FormSocial assumes about one credit per character (not confirmed per model). Say it like this: "This will speak 5 beats, about 168 characters, and use about that many credits; you have 380000 left. Shall I go?" A fit that re-reads a line costs that line's characters again, so the real spend can be higher. FormSocial refuses a script when the credits left are fewer than the estimate.

## Fitting a line to its window

With `fit: true` the job reads the line once, measures how long the speech really is (from the first letter to the last, so pauses at the edges do not count) and, if it runs over, reads it again faster. Speed stays between 0.7 and 1.2 and never goes below 1.0 for a refit; at most two refits are made. A model that cannot change speed keeps its first read and says so in the job note. When a take still overruns at the fastest speed, do not push the speed: shorten the line.

To shorten a line:

1. Cut words that the picture already shows (`on_screen` tells you what the viewer sees).
2. Save the new line with `beat_save` (send `id` and `line`). Beat edits do not need the script `rev`.
3. Generate that one beat again with `voice_generate_beat` and `fit: true`. Say so first; it costs credits.

Alternatively widen the window with `beat_save` (`end_ms`), only if the next beat starts later and `length_ms` allows it.

## Choosing takes

A script job chooses automatically when every non-empty beat got a ready take and nothing was chosen before. Otherwise choose by hand. Prefer the take with `overrun_ms` of zero or less; if several fit, prefer the one the person says sounds better, not the one you guess. Do not generate more takes to compare unless asked.

## Brand pronunciation

Rules are applied before speaking. FormSocial starts with two: `formai.studio` is spoken as "form A I dot studio" (not case sensitive) and `FormAT` as "format" (case sensitive, so the ordinary word "format" is untouched). Matching is case sensitive when the rule says so, rules are tried in order and the first match wins.

To change them: `dictionary_get`, then `dictionary_set` with the whole list, because it replaces every rule. Sending only the new rule deletes the others. Each rule has `find`, `say` and `case_sensitive`. If speech comes out wrong for a name with a dot or a capital in it, tell the person and listen to the take before adding a rule; whether a dot inside a find text matches is not confirmed.

## What a good result looks like

- The person agreed to the character estimate before any generator ran.
- Every non-empty beat has a chosen take with `overrun_ms` at or under zero, or you told the person which beats still overrun and by how much.
- Silent beats stayed silent.
- You stated the credits used (the take's `cost_credits`, summed) and the credits left from `elevenlabs_status`.

## When a tool answers with an error sentence

- No key (`no_key`): ask the owner to set the ElevenLabs key in Settings. Do not retry.
- No voice (`no_voice`): pick one with `voices_list`, save it with `script_save` (`id`, `rev`, `voice_id`), then ask before generating.
- Not enough credits (`low_credits`) or ElevenLabs says the credits are used up: stop, report the number from `elevenlabs_status`, and ask the person what to do. Never try a smaller model quietly.
- No lines to speak (`no_lines`): the script has only silent beats; write lines first.
- Beat refused for overlap or past the end: the sentence names the beat; fix its times with `beat_save`.
- Busy (`elevenlabs_busy`, after FormSocial already retried four times): wait a minute and try once more, then ask.
- A `failed` take: read its `error`, report it, and do not regenerate in a loop. One retry at most, and only if the error says to try again.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
