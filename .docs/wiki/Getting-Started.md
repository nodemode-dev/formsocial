# Getting Started

This page takes a new computer from nothing to a signed-in FormSocial with your own posts loaded.

## The released app

FormSocial is built and released by formcompiler for macOS, Windows (an installer and a portable zip) and Linux (`.deb`, `.AppImage`); download it through formai.tools, as the README's Download table links. The desktop app needs nothing else installed except ffmpeg and ffprobe on the PATH for audio and video work ([[Desktop-App]]).

For Android 14 or later on arm64 there is `formsocial-[version]-android-arm64.apk`, from formcompiler's experimental Android build when the release carries one. It is not yet run on a device by the maintainers ([[Android]]).

## From source

What you need:

- Go 1.26 or newer and Node 22 or newer.
- ffmpeg and ffprobe for audio and video work. `./formsocial_oc_install` looks for them. `FORMSOCIAL_FFMPEG` and `FORMSOCIAL_FFPROBE` name other programs if they are not on the path.
- An ElevenLabs account and API key, only for voice-over, sound effects and music.

## Install and boot

```
./formsocial_oc_install
./formsocial
```

On Windows, run `cd web && npm install` once, then `formsocial.bat` (it starts the same two programs; `formsocial.bat where` and the other subcommands pass through to `go run ./cmd/formsocial`). `make install`, `make dev`, `make build` and `make check` wrap the macOS and Linux scripts.

`./formsocial` starts the server on `http://127.0.0.1:8790` and the Vite development client on `http://localhost:5760`. Open the second address. The development client proxies `/api` and `/mcp` to the server and listens on this computer only.

For one program instead of two, run `./build_app`. It builds the web client and writes one binary, formsocial in the bin folder, that serves the client itself (and then the desktop app; `--server-only` stops after the binary). `./formsocial where` prints the address, the data folder, the database and key file paths, and every setting the program reads. `./formsocial version` prints the version.

## First sign-in

The first person to open FormSocial creates the owner account. Everyone after that is added by the owner under Settings, People. The owner can change the outside-agent choice, save the ElevenLabs key, add accounts for platforms, import posts and run owner-only tools.

Everything FormSocial keeps is in the data folder (default `data` beside the program when run from source, `~/FormSocial` in the desktop app): the database, media, audio and renders. Since v0.9.0 the secrets (account tokens, sign-in secrets, webhook secrets, the ElevenLabs key) are not in the database: they are kept in the system keychain (macOS Keychain, Windows Credential Manager, a Linux Secret Service), or, where there is none, in `secrets.sealed` in the data folder with its key `secrets.key` in your config folder (`formsocial-keys` under Application Support on a Mac or `%APPDATA%` on Windows, `formsocial` under `$XDG_CONFIG_HOME` on Linux), never beside it. `./formsocial where` says which is in use. Back up the data folder as one piece, and the key folder too when the sealed file is used: without its key the stored secrets cannot be read again. An older `secret.key` in the data folder is read once at the first start of v0.9.0, its secrets moved, and then removed.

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
