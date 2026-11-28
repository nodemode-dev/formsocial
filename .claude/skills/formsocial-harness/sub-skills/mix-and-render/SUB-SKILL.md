---
name: mix-and-render
description: "Builds a FormSocial post's audio mix and renders it onto every silent video size. Use when the person asks to put the voice, music and effects onto the clips, set ducking or loudness, render 4x5, 9x16 and 16x9, check a finished render, or hand the edit to FormCut."
---

# Mix and render

## When to use

The post has silent video clips attached and chosen takes (voice, and optionally music and effects). The person wants finished videos with sound, one per clip. Rendering uses ffmpeg on the machine that runs FormSocial; it spends no ElevenLabs credits.

## Tools in order

1. `post_get`: confirm the clips are attached with role `clip`. A post renders once per attached video clip, so attach each size first (4x5, 9x16, 16x9) with `post_attach_asset`.
2. `takes_list` with `post_id`: confirm which takes are chosen. Voice takes come from the script's beats.
3. `mix_get`: read the mix and its `rev`. If none is saved you get a default mix with `rev` 0 and an empty `id`; it is built from the chosen takes.
4. `mix_save` only if something must change. Send `post_id`, the `rev` you read and the fields to change. `layers`, if sent, replaces every layer, so send the full list.
5. `render_post`: one job per clip. For one video only, `render_asset` with `post_id` and `source_asset_id`.
6. `job_wait` for each job id in turn.
7. `renders_list`: read each render's `status` (pending, running, ready, failed) and `output_asset_id`.
8. `asset_get` on each output: confirm it is a video, with the same shape as its source and the same length.
9. `fmc_export` with `post_id` and `source_asset_id` if the person wants to fine-tune in FormCut. It returns a path on the server.

## The mix

A layer has `take_id`, `kind` (voice, sfx or music), `start_ms`, `gain_db`, `fade_in_ms`, `fade_out_ms`, `duck` and `loop`.

- Voice layers start where their beat starts.
- Music normally has `duck` true so it drops under speech, `loop` true so it fills the clip, a gain below the voice (the default build uses -8 dB) and a short `fade_out_ms`.
- `duck_db` is how far ducked layers drop under speech; the default is -12. Use a negative number.
- `target_lufs` is the loudness the finished file aims at; the default is -14. It must be negative.
- `peak_db` is the highest peak allowed; the default is -1. FormSocial sets one overall gain so the file reaches the target without exceeding the peak, and it does not squash the sound. When the peak is the limit the file ends up quieter than the target; that is expected.
- Ducking is an approximation made with a compressor, not a hand-drawn envelope. Fine-tune in FormCut if the person needs exact dips.

## Checking a render

A good render: `status` is `ready`; the output is a video with the source's shape and length; the job result's `loudness.integrated_lufs` is close to the target and `true_peak_db` is under the ceiling. Report those numbers. Subtitles for a render are made from the beat lines and can be downloaded by the person from the app.

## What to do when a render looks wrong

Do not re-render hoping for a different result; the same mix gives the same file. Change the cause first: a layer's gain, the duck depth, which take is chosen. Then render that one clip with `render_asset`, not the whole post.

## When a tool answers with an error sentence

- No clips (`no_clips`): attach at least one video with role `clip`.
- Nothing to mix (`nothing_to_mix`): no take is chosen yet. Choose takes first (voice-over and sound sub-skills).
- Busy (`busy`): a render of that clip is already running; `job_wait` on it instead of starting another.
- ffmpeg or ffprobe missing: the person must install FFmpeg on the computer that runs FormSocial; the sentence says how. Stop.
- Stale mix: `mix_get`, then redo the change with the new `rev`.
- Bad mix (`bad_mix`): a value is out of range, for example a positive `target_lufs`; use the ranges above.
- Take missing (`take_missing`) on `fmc_export`: a layer points at a take whose audio is gone; choose another take.
- A render `failed`: read its `error` in `renders_list`, tell the person, and fix the named cause once.
- Refusals about outside agents: follow `sub-skills/connect-server/SUB-SKILL.md`.
