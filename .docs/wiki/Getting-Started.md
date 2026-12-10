# Getting Started

This page takes a new computer from nothing to a signed-in FormSocial with your own posts loaded.

## What you need

- Go 1.26 or newer and Node 22 or newer.
- ffmpeg and ffprobe for audio and video work. `./formsocial_oc_install` looks for them. `FORMSOCIAL_FFMPEG` and `FORMSOCIAL_FFPROBE` name other programs if they are not on the path.
- An ElevenLabs account and API key, only for voice-over, sound effects and music.

## Install and boot

```
./formsocial_oc_install
./formsocial
```

`./formsocial` starts the server on `http://127.0.0.1:8760` and the Vite development client on `http://localhost:5760`. Open the second address. The development client proxies `/api` and `/mcp` to the server and listens on this computer only.

For one program instead of two, run `./build_app`. It builds the web client and writes one binary at `bin/formsocial` that serves the client itself. `./formsocial where` prints the address, the data folder, the database and key file paths, and every setting the program reads. `./formsocial version` prints the version.

## First sign-in

The first person to open FormSocial creates the owner account. Everyone after that is added by the owner under Settings, People. The owner can change the outside-agent choice, save the ElevenLabs key, add accounts for platforms, import posts and run owner-only tools.

Everything FormSocial keeps is in the data folder (default `data/`): the database, media, audio, renders and `secret.key`, the 32-byte key that seals every stored secret. Back the folder up as one piece. Without `secret.key` the stored keys and tokens cannot be read again.

## The ElevenLabs key

Open Settings, then ElevenLabs, paste the key and save. A key saved there wins over the `ELEVENLABS_API_KEY` environment variable. The same page shows the plan, the credits used and left, the default voice and models, and a Refresh voices button. Without a key everything else still works and every generate button says to add one. The key is never shown again after it is saved.

## Import your own posts

Posts you already have can come in from three kinds of file on the server's own disk. Importing is owner only, and the order matters:

| Step | Import | Makes |
|---|---|---|
| 1 | A folder of post folders, each with its clips and a caption file | the apps, the posts, and the clips and images attached to them |
| 2 | A voice-over scripts Markdown file | the scripts and their timed beats, linked to their posts |
| 3 | An X post kit HTML file (a `var APPS = [...]` list; an app's `url` becomes its texts' link) | the X texts on those posts |

Each import answers with a report of what was added, what was skipped and any warnings. Running one twice changes no counts. Scripts changed in the app after an import are kept and listed as skipped on the next import. That check sees only edits saved as a whole script, and scripts imported before this check existed are overwritten once more on their first re-import.

## Where next

[[Posts-and-Review]] · [[Voice-over-and-Render]] · [[Publishing]]
