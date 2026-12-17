# Android

FormSocial for Android (v0.9.0, FFmpeg inside since v0.9.1) is the same Go server and the same window as the desktop app. The server is cross-compiled for android/arm64 and shipped in the APK as a native program; a Kotlin shell starts it on the device, hands it the key store's data key, and shows the window in a WebView signed in once. Android 14 (API 34) or later, arm64 only. **In testing:** the APK builds in formcompiler's experimental Android job, but it has not been run on a device by the maintainers.

## Layout

| Path | What lives there |
| --- | --- |
| `setup/build_android` | The build: the window, the server for android/arm64, FFmpeg from formai-binaries, notices, `./gradlew assembleRelease`, the APK copied to the release-dist folder |
| `setup/ffmpeg-android.sha256` | The nine pinned Android FFmpeg files (two programs, seven libraries) of formai-binaries' `ffmpeg-7.1.5-3` |
| `android/app/build.gradle.kts` | `minSdk 34`, `targetSdk 35`, arm64-v8a, `versionName` from `web/package.json`, signing from `FORMAI_ANDROID_*` (then `FORMPDF_ANDROID_*`), else the debug key. No Chaquopy: the server is Go |
| `android/app/src/main/java/ai/nodemode/formsocial/Engine.kt` | Starts `libformsocial_server.so` on `127.0.0.1:8790` (a free port if taken), the data key on stdin, FFmpeg paths, the window key and address from stdout |
| `android/app/src/main/java/ai/nodemode/formsocial/MainActivity.kt` | The WebView, `window.__FORM_PLATFORM__` (desktop, tablet, phone), files shared in, the save bridge (`saveText`, `saveUrl`), Custom Tabs for sign-in, the Termux bridge |
| `android/app/src/main/java/ai/nodemode/formsocial/Files.kt` | Copying shared files in, and a server file into the document the person picked |
| `android/app/src/main/java/ai/nodemode/formsocial/SecretKey.kt`, `Termux.kt`, `EngineProvider.kt` | The family's shared files, unchanged but for the package line |
| `web/src/android.ts` | The page's side: form factor, Termux, incoming files, `saveTextFile` and `saveUrlFile` |
| `android/README.md`, `android/HASHOUT_LOG.md` | The short how-to and the reasons |

## How the APK is built

```sh
setup/build_android [VERSION]    # VERSION defaults to web/package.json's
```

It writes formsocial-VERSION-android-arm64.apk into the release-dist folder. It needs Java 17, the Android SDK (`ANDROID_SDK_ROOT` or `ANDROID_HOME`), Go (the `go.mod` version), Node 22, curl and sha256sum; the NDK 28.2.13676358 is installed unless `NDK_HOME` names one. The server is built with `GOOS=android GOARCH=arm64` and cgo against the NDK at API 34, so names resolve through Android's resolver. FFmpeg comes from formai-binaries' release for `aarch64-linux-android`; every file is checked against the pins before it is packed. Without pins the build stops unless `FORMAI_ANDROID_ALLOW_MISSING_BINARIES=1`, and then the app says that mixing and rendering are not in the build.

In a release, formcompiler's experimental `android` extra runs `setup/build_android "$FORMCOMPILER_VERSION"` and attaches the APK; a failed experimental extra does not block the desktop release ([[Releases]]).

## What works and what does not

| Works | Not on Android |
| --- | --- |
| Posts, variants, review, voice-over with your ElevenLabs key, mixing and rendering with the bundled FFmpeg, publishing, recipes and webhooks | Terminals inside the app (`internal/agentrun` does not start them; agents start in Termux) |
| Files shared in (VIEW, SEND, SEND_MULTIPLE of `video/*` and `image/*`, `content:` only, 20 files, 512 MB each, 1 GB in all) start a post | The desktop app's folder picker (Choose...); Connect a Folder has not been tried on Android |
| Connect for X and YouTube in a Custom Tab (Google refuses sign-in inside a WebView), the callback to `127.0.0.1:8790` on the device | Instagram and Threads, unless the phone's FormSocial is reachable at a public https address |
| The Assistant, Ollama by address, Claude Code, Codex, OpenCode and Grok Build in Termux (with its Run commands permission) | |

## Saving through ACTION_CREATE_DOCUMENT

Every save on Android goes through the save sheet. The WebView ignores a link's `download` attribute, so the window never relies on it there: text exports (Post as JSON, Captions as Text, the review file) call `saveText`, and server files (rendered videos) call `saveUrl` with the path and a name. `MainActivity` opens `ACTION_CREATE_DOCUMENT`, and `Files.download` (with the WebView's own cookie for the server) or the text itself is written into the picked document. The `DownloadListener` handles responses sent as attachments the same way. Nothing writes to shared storage directly.

## Keys

`SecretKey.kt` keeps a 32-byte data key wrapped by an Android Keystore key in the app's no-backup files; the server seals account tokens, OAuth secrets, webhook secrets, provider keys and the ElevenLabs key with it in its data folder (`FORMSOCIAL_KEY_PIPE=1`). If the key cannot be unwrapped the server does not start and the app shows why; nothing makes a new key in its place.

## The contract

1. Never edit `SecretKey.kt`, `Termux.kt` or `EngineProvider.kt` beyond the package line.
2. Every save to a user-visible place goes through `ACTION_CREATE_DOCUMENT`.
3. The data key reaches the server only on stdin and is zeroed after.
4. FFmpeg files are pinned; a new FFmpeg release means new pins from its published record.

## Related

[[Manual-Android-and-Touch]] · [[Architecture]] · [[Releases]] · [[Troubleshooting]]
