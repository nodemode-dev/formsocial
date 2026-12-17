# Manual: Android and Touch

FormSocial for Android runs the same server and window as the desktop app, inside the app, on a phone or tablet with Android 14 or later (arm64). It is new in v0.9.0 and **in testing**: it has been built, but not yet run on a device by the maintainers, so expect rough edges.

## Install

Download `formsocial-[version]-android-arm64.apk` from the release when it carries one (FormSocial's releases are published from FormCompiler, whose Android build is experimental and may be missing from a release), open it on the device and allow the install.

## The window on Android

- A wide screen with a mouse gets the desktop layout; a tablet a touch-sized one; a phone one column.
- The app opens signed in, as in the desktop app.
- The menus are one row at the top. Minimize, Maximize or Restore and Use the Desktop's Titlebar are greyed out.

## What works

- Writing posts and variants, review, voice-over, sound effects and music with your ElevenLabs key, mixing and rendering (v0.9.1 carries FFmpeg in the app), publishing, recipes and webhooks.
- **Share into FormSocial:** share videos and pictures from another app (Gallery, Files) to FormSocial to start a post with them: up to 20 files, 512 MB each and 1 GB in all.
- **Connect for X and YouTube** opens the platform's sign-in in a Custom Tab; it finishes when you come back to FormSocial. Every other platform takes pasted details.
- **Agents:** the chat through the Assistant, Ollama by its address, and Claude Code, Codex, OpenCode and Grok Build started in Termux, once Termux is installed and FormSocial may run commands there (Android settings, Apps, FormSocial, Permissions, Additional permissions, Run commands in Termux environment).

## Saving on Android

Every export goes through Android's save sheet (`ACTION_CREATE_DOCUMENT`), so you choose the folder and the name: Post as JSON, Captions as Text, rendered videos from Audio's Renders list, and the review file. If you cancel, nothing is saved.

## Not available on Android

- Terminals inside the app (agents start in Termux instead).
- Connect a Folder... has not been tried on Android: its Choose... button is the desktop app's picker, so the path would have to be typed by hand. Sharing files into FormSocial is the way that was built for Android.
- Publishing to Instagram and Threads still needs FormSocial reachable at a public https address, which a phone usually is not.

## Keys on Android

Account tokens, sign-in secrets, webhook secrets, provider keys and the ElevenLabs key are sealed in the app's storage with a key the Android Keystore protects. If that key cannot be opened, FormSocial does not start and says why; nothing makes a new key in its place.

## Related

[[User-Manual]] · [[Android]] · [[Manual-Publishing]]
