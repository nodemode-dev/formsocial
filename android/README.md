# FormSocial for Android

The Android app is the same server and the same window as the desktop app. `setup/build_android` builds it from the repository root into `release-dist/formsocial-<version>-android-arm64.apk`.

- The Go server is cross-compiled for `android/arm64` with the NDK (cgo, so names resolve through Android's own resolver) and ships as `lib/arm64-v8a/libformsocial_server.so`. `Engine.kt` starts it from the app's native library folder as its own process on `127.0.0.1:8790`, hands it the key store's data key on standard input, reads the window key and the address from its standard output, and the WebView signs in once through `/desktop/enter`.
- Keys: `SecretKey.kt` (the family's shared file) keeps a 32-byte data key wrapped by an Android Keystore key in `noBackupFilesDir/formsocial-secrets.wrapped`. If it cannot be unwrapped the server does not start and the app shows why; nothing makes a new key in its place. The server seals account tokens, OAuth secrets, webhook secrets, provider keys and the ElevenLabs key with it in `files/formsocial/secrets.sealed`.
- Files from other apps: VIEW and SEND of `video/*` and `image/*`, `content:` addresses only, up to 20 files, 512 MB each and 1 GB in all, start a new post from them. Every export goes through Android's save sheet.
- Sign-in to X and YouTube opens a Custom Tab; the platform sends it back to `http://127.0.0.1:8790/api/oauth/callback` on the device, and FormSocial finishes the sign-in when you return to it. The other platforms take pasted details and need no sign-in page.
- Agents: the chat answers through the provider chosen in Settings, Agents, Assistant; Ollama is reached by its address; Claude Code, Codex, OpenCode and Grok Build start in Termux (`Termux.kt`). Terminals do not run inside the app.
- `EngineProvider.kt` answers other Form apps signed with the same key with the server's address and window key (contract C9).
- FFmpeg comes from formai-binaries' `ffmpeg-7.1.5-3` release for `aarch64-linux-android`, every file checked against `setup/ffmpeg-android.sha256` before it is packed. With no pins recorded the build needs `FORMAI_ANDROID_ALLOW_MISSING_BINARIES=1` and mixing and rendering say they are not in this build.

Android 14 (API 34) or newer, arm64.
