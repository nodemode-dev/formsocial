<h1 align="center">FormSocial</h1>

<p align="center">
  <b>Social posts for the Form family: write, review, voice and publish.</b><br>
  One Go binary with the web client inside it and one SQLite file. Private, for internal use.
</p>

<p align="center">
  <img alt="version 0.1.0" src="https://img.shields.io/badge/version-0.1.0-eef0f4?style=flat-square">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-vanilla-3178C6?style=flat-square&logo=typescript&logoColor=white">
  <img alt="License: GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-3a3a3a?style=flat-square">
  <img alt="Status: scaffold" src="https://img.shields.io/badge/status-scaffold-d69e2e?style=flat-square">
</p>

## What is here in 0.1.0

The scaffold: the server, sign-in, the database with its whole first schema, sealed secrets, the job queue, the event stream, and the web shell with one empty section per area. The features (posts, ElevenLabs audio, render, review, agents, MCP, publishing) arrive in the next versions and each section says so.

## Quick start

Needs Go 1.26 or newer and Node 22 or newer. ffmpeg and ffprobe are needed later for audio and video work.

```bash
./formsocial_oc_install
./formsocial
```

Then open `http://localhost:5760`. The first person to sign in creates the owner account.

## Ports

| What | Address | Note |
| --- | --- | --- |
| Server | `http://127.0.0.1:8760` | `FORMSOCIAL_ADDR` changes it; `/healthz` answers when it is up |
| Development client | `http://localhost:5760` | Vite, local only (`server.host` is false), proxies `/api` and `/mcp` to the server |

## Commands

| Command | What it does |
| --- | --- |
| `./formsocial` | server and development client together |
| `./formsocial where` | prints the address, the data folder and every setting it reads |
| `./formsocial version` | prints the version |
| `./build_app` | builds the web client and one binary at `bin/formsocial` that serves it |
| `make check` | `go vet` and the TypeScript check |

## Where things live

| Path | What |
| --- | --- |
| `cmd/formsocial/` | the program and its verbs |
| `internal/contract/` | every shared type and service interface; the one place the parts meet |
| `internal/server/server.go` | where modules are wired, by hand |
| `internal/store/migrations/` | numbered SQL, embedded in the binary |
| `web/src/api/types.ts` | the same types for the web client |
| `web/src/views/<area>/` | one folder per section, registered in `web/src/views/registry.ts` |
| `web/src/ui/theme/` | colour and spacing tokens, and the one z-index scale |
| `data/` | the database, media, audio, renders and `secret.key` (never committed) |

## Licence

GPL-3.0-only. Copyright (C) 2026 NodeAgentc, Inc. See `LICENSE`, `NOTICE` and `LICENSES.md`.
