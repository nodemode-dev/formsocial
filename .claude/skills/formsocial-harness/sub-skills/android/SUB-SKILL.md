---
name: android
description: "FormSocial on an Android phone, tablet or desktop-mode device: what runs there, how an agent reaches it, Termux agents, Ollama by address, shared files, Connect sign-in and what is not in the Android build. Use when the person runs FormSocial on Android, mentions Termux, the APK, a Custom Tab sign-in, or a feature that says it is not in the Android build."
---

# FormSocial on Android

## What runs there

- The same server and window as the desktop app, inside the app. The server listens on `http://127.0.0.1:8790` on the device (or a free port if that one is taken).
- Android 14 or newer, arm64. Desktop, tablet and phone layouts; the full menu row is at the top on every size and scrolls sideways on a narrow phone.
- Terminals do not run inside the app. Agent programs (Claude Code, Codex, OpenCode, Grok Build) start in Termux from the agent panel's Termux agents tab, which lists only the ones Termux reports.
- The chat in the agent panel answers through the provider chosen in Settings, Agents, Assistant. Ollama is reached by its address from the Ollama tab, on another computer or in Termux.

## Reaching the MCP server from Termux

An agent inside Termux on the same device connects to `http://127.0.0.1:8790/mcp` with a token from Settings, Agents in `FORMSOCIAL_MCP_TOKEN`, exactly as on a computer. See `../connect-server/SUB-SKILL.md`.

## Shared files and exports

- Videos and pictures shared into FormSocial from another app start a new post with them (up to 20 files, 512 MB each).
- Every export opens Android's save sheet; the person picks where it goes.

## Connect (X and YouTube)

Connect opens the platform's sign-in in a Custom Tab. The platform sends it back to `http://127.0.0.1:8790/api/oauth/callback` on the device; the person returns to FormSocial, which finishes the sign-in. The platform must allow that address (X: the callback URL in the app settings; YouTube: a Desktop app OAuth client). The other platforms take pasted details. No platform is left without a way to sign in on Android.

## Not in every Android build

Mixing audio and rendering video need FFmpeg. A build without it says so when you call `mix_*` or `render_post`: tell the person in those words and suggest mixing and rendering on a computer. Writing, voice-over, review and publishing work.
