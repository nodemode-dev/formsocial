# HASHOUT_LOG · android

- `app/src/main/java/ai/nodemode/formsocial/Engine.kt`: the server listens on 127.0.0.1:8790, the desktop's port, so the OAuth callback a person registers for X or YouTube is the same on the desktop and on Android; if the port is taken the server picks a free one and Connect shows the address the platform must allow.
- `Engine.kt`: the data key goes to the server as one hex line on standard input and is zeroed in Kotlin at once; it never goes into the environment or a file.
- `Engine.kt`: FORMSOCIAL_FFMPEG and FORMSOCIAL_FFPROBE point at the bundled programs when the build carries them, and at a name that does not exist otherwise, so the server's own lookup fails and says plainly that this build has no FFmpeg.
- `MainActivity.kt`: files shared into the app are copied to the cache with a size cap and handed to the window as `/__android/incoming/<id>`, served once by `shouldInterceptRequest` and deleted, rather than as base64 through evaluateJavascript, because videos are large.
- `MainActivity.kt`: `openAuth` opens only https addresses in a Custom Tab (a browser if none), never the WebView, because Google refuses sign-in inside embedded web views.
- `Files.kt`: a download from the window carries the WebView's own cookie for the server, since every media route needs the session.
- `SecretKey.kt`, `Termux.kt`, `EngineProvider.kt`: the family's shared files, unchanged except the package line.
- `MainActivity.kt`: the window asks for a file save with `saveUrl` (a path on the server, the file's name) instead of a link with `download`, because the WebView ignores that attribute and would open a rendered video in place; the save sheet comes up and `Files.download` copies the file into what the person picked. The DownloadListener stays for responses sent as attachments.
