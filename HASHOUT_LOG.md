# HASHOUT_LOG

Why the code is the way it is, one line per decision, each naming its file. Newest at the bottom.

- `internal/agentlookup/cmdline.go`: on Windows a .cmd or .bat starts through cmd.exe, which acts on `& | < > ^ ( ) ! % "` even inside quotes, so every word is checked first (`CmdSafe`, the Go port of `cmd_safe` in the family finder 1.2.0) and a refused word stops the start instead of running; an npm, pnpm or bun shim is started as the node or bun script it names, so no cmd.exe is involved at all.
- `internal/agentlookup/cmdline.go`: when the program's path and another word both have a space, the words that name files are retried by their Windows short (8.3) names before refusing; `shortName` is in `session_windows.go` and answers nothing elsewhere.
- `internal/agentrun/claudechat.go`: the Chat message goes to `claude -p` on standard input, never as a word on its command line, so no shell, no cmd.exe and no process list ever sees it; the words left (the MCP file, the tool prefix, the note, the session id) are FormSocial's own.
- `internal/agentlookup/agentlookup.go`: the program table follows the family finder 1.2.0: Grok (`grok`, folders `~/.grok/bin`, and on Windows `%USERPROFILE%\.grok\bin` and `%LOCALAPPDATA%\Programs\grok`), Cursor's own Windows install line, and `InstallArgv`, which runs an install line in PowerShell on Windows (an .exe, so cmd.exe never reads it) and in the login shell elsewhere.
- `web/src/dock/`: the shared dock 2.3.0, copied whole from the family reference and never edited here; `MANIFEST.json` holds the hash of every file, and `internal/agentrun/service.go` reports the same number as `DockContract`.
