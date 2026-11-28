# Voice-over and Render

FormSocial turns a post's silent video into a finished video with voice-over, sound effects and music from the owner's own ElevenLabs account, then renders one file for each size. Nothing here has been run against the real ElevenLabs API: it was exercised against a stand-in made from ElevenLabs' documented answers.

## Layout

| Path | What lives there |
|---|---|
| `internal/elevenlabs/` | the ElevenLabs client, voices, models (with a built-in list when there is no key) |
| `internal/script/` | scripts, beats and their status |
| `internal/voice/` | the jobs that speak beats and scripts, make sound effects and music, and the cost estimate |
| `internal/render/` | the mix, loudness and the ffmpeg render, the FormCut project export |
| `internal/media/` | the library of videos, pictures and audio |
| `web/src/views/audio/` | the Audio screen |

## How it works

A script has beats. A beat has a start and end time, what is on screen, and the line to speak; a line of "(no VO)" stays silent. A take is one generated audio file, with its length and how far it overruns its window.

1. Voice a beat, then the script. With fit on, a line that runs past its window is read again faster (speed between 0.7 and 1.2, at most two re-reads). When a take still overruns, shorten the line.
2. Choose a take for each beat. A whole-script job chooses automatically when every spoken beat got a take and nothing was chosen before; the replace option chooses the new takes instead.
3. Add sound effects and music for the post. Music normally ducks under speech and loops to fill the clip.
4. The mix holds the layers, the duck depth (default -12 dB), the loudness target (default -14 LUFS) and the peak limit (default -1 dB). One overall gain brings the file to the target without passing the peak, so a peak-limited file ends quieter than the target.
5. Render makes one file per attached clip, with the video stream copied and the audio replaced. A render that would change nothing since the last ready one returns that render unless forced.

Brand names are spoken by pronunciation rules: `formai.studio` as "form A I dot studio" and `FormAT` as "format" to start with. Saving the rules replaces every rule.

## Credits

The four generators spend ElevenLabs credits. FormSocial assumes about one credit per character, which is not confirmed for every model, and an estimate route lists the problems (no key, no voice, a line too long, too few credits) before anything is spent. Rendering spends no credits.

## The contract

1. Anything that calls ElevenLabs or ffmpeg runs as a job and reports progress; it never blocks a request.
2. Secrets come only through the secrets service. The ElevenLabs key is never returned or logged.
3. A script's status follows its sound: it becomes voiced when every spoken beat has a chosen take, and moves back when a line, time or take changes.
4. Ducking is a compressor approximation, not a drawn envelope. Fine-tune exact dips in FormCut with the project export.

## Related

[[Posts-and-Review]] · [[Publishing]] · [[Agents-and-MCP]]
