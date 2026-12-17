# Manual: Audio

Audio (Alt+Mod+2) turns a post's silent video into a finished one: a timed voice-over script spoken by an ElevenLabs voice, sound effects and music, a mix, and one rendered video for each size of the post's clip. It uses your own ElevenLabs account; without a key, everything else in FormSocial still works and each generate button says to add one (Settings, ElevenLabs).

## Scripts and beats

The **Scripts** list on the left shows each script with its **Length** and whether it is **Not voiced**, **Voiced** or **Rendered**; search or filter it. Pick one to open it.

A script is a list of **beats**. Each beat has a start and end time, what is on screen, and the line to speak. A line of "(no VO)" stays silent. Scripts come from the voice-over scripts import ([[Manual-Posts]]) or are written here.

- **Approve Script** marks it ready; **Set Script Back to Draft** opens it for changes again.

## Voices

The header shows the **Default voice**, the **Model**, the characters and **Credits left**. **Pick a voice** opens the voice list (Audio > **Voices...**, **Find a voice**); star a voice to **Keep this voice at the top of the list**. Without a key the header says **ElevenLabs is not set up** with **Open Settings**.

## Voicing

- **Voice This Beat** (Mod+Enter) speaks the selected beat.
- **Voice All Beats** / **Voice the whole script** (Shift+Mod+Enter) speaks every spoken beat, after showing an estimate. **Replace the chosen takes** lets the new takes replace the ones you chose.
- With fit on, a line that runs past its window is read again faster, up to twice. When a take still overruns, shorten the line.
- **Try Again** makes another take of the same beat.
- **Choose Take...** picks which take a beat uses. A script becomes Voiced when every spoken beat has a chosen take, and goes back when a line, a time or a take changes.

Voicing spends ElevenLabs credits (about one credit per character; this is FormSocial's estimate, not a confirmed figure for every model). Rendering spends none.

## Sound effects and music

**Add Sound Effect...** and **Add Music...** open **Sound effects and music**: describe what it should sound like (for example "A soft whoosh as the logo lands" or "Calm synth bed, slow pulse, no vocals"), set the **Length** (3 seconds to 5 minutes), and for music **Instrumental** and **Loops**, then **Generate**. These belong to the post, so every size gets them.

## Pronunciation

**Pronunciation Dictionary...** opens **Brand pronunciation**: rules that say how a word is spoken (for example SQL as "sequel"), each **Exact** or by **Case**. **Save and sync** saves them and sends them to ElevenLabs once a key is set. The rules start empty, and saving replaces every rule.

## The mix

**Mix...** shows every layer: each chosen **Voice take**, each **Effect** and the **Music**, with **Start**, **Gain**, **Fade in**, **Fade out**, **Loop** and **Duck**. "Music goes down under the voice by" sets the **Duck depth** (12 dB unless changed), **Target loudness** is in LUFS (-14 unless changed), and **Highest peak** is the limit (-1 dB). One overall gain brings the file to the target without passing the peak, so a peak-limited file ends quieter than the target. The mix saves as you change it.

## Renders

**Render Every Size** (Shift+Mod+E) makes one video per attached clip size with the video copied as it is and the audio replaced. The **Renders** list shows each size: **Render this size**, **Render again**, its state (Waiting, Rendering, Ready, Failed) and the video when it is ready. A ready render can be downloaded from the list (on Android through the save sheet). The newest ready render is what Publish sends. FormSocial can also write a FormCut project of the mix for fine edits there.

A post with no clips says **This post has no video clips**; clips come from the social folder import or are attached in Posts.

## Related

[[User-Manual]] · [[Manual-Posts]] · [[Manual-Publishing]] · [[Voice-over-and-Render]]
