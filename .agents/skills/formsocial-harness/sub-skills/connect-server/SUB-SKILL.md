---
name: connect-server
description: "Connects an agent to the FormSocial MCP server and checks that it works. Use when the formsocial tools are missing, a call answers 401, 403 or a connection error, the person asks how to make a token, or a write tool says outside agents may not make changes."
---

# Connect to the server and check it

## When to use

At the start of a session, and any time a formsocial tool fails to run at all (as opposed to answering with a sentence about the person's request).

## What a good setup looks like

- The server is named `formsocial`. In Claude Code its tools appear as `mcp__formsocial__[tool]`.
- The address is `FORMSOCIAL_MCP_URL`, default `http://127.0.0.1:8790`; the endpoint is that address plus `/mcp`.
- The token is in the environment variable `FORMSOCIAL_MCP_TOKEN`, never in a file or in the chat. A token made in Settings, Agents starts with `fsl_`.
- In this repository `.mcp.json`, `.cursor/mcp.json` and `.codex/config.toml` already point at the server. For another computer copy a file from `examples/agents/`. `formsocial agents install` writes the entry for every program found on the machine.

## The two-call check

1. `elevenlabs_status`: read-only, small. It proves the token works and tells you whether an ElevenLabs key is set and how many credits are left.
2. `posts_list` with `limit` 1: proves the posts part is available.

A good result: both answer without an error. `elevenlabs_status` may say no key is set; that only matters for voice-over.

## What an error means

| What you see | What it means | What to do |
| --- | --- | --- |
| The tools are not in your list at all | The program did not load the entry | Ask the person to run `formsocial agents install` or copy the right file from `examples/agents/`, then restart the program |
| 401, or a sentence saying the token is unknown or has run out | `FORMSOCIAL_MCP_TOKEN` is missing, wrong or expired | Tell the person to make a token in Settings, Agents and export it where the program starts. Do not ask for the token itself |
| 403 | The request carried an Origin FormSocial does not accept | A browser page is calling the endpoint; use an agent program or the stdio form (`formsocial mcp`) |
| Connection refused | FormSocial is not running at that address | Ask the person to start it with `./formsocial`; check `FORMSOCIAL_MCP_URL` |
| "FormSocial has not yet been told whether outside agents may make changes" | The setting `mcp.outside_agents` is `ask`, so write tools are refused for tokens made in Settings | Reading still works. Tell the person to choose Allowed in Settings, Agents, or to work from the agent panel inside FormSocial. Stop; do not try other write tools |
| "FormSocial does not let outside agents make changes" | The setting is `blocked` | Same as above; a person can allow it in Settings, Agents |
| "that part of FormSocial is not available in this build" | One slice is not wired in this build | Say which tool failed and carry on with other work |
| The three import tools refuse | Importing needs the owner | Ask the owner to make the token, or to run the import from Settings |

The setting is read on every call, so the person's change takes effect at once. Call the same tool again after they say they changed it.

## Which tokens can do what

- A token made by FormSocial's own agent panel (a tab token) may call every tool. The person opened that panel, so the server treats its agent as acting for them.
- A token made in Settings, Agents (an api token) always may call the read-only tools, and the write tools only when the setting is Allowed.
- `tools/list` shows every tool to every token, so you can see what exists even when a change would be refused.

## Telling a skill problem from a server problem

If a tool fails, call it directly once with the smallest arguments (`apps_list` takes none). If that fails too, the problem is the connection, not the way you used the tool. Report the exact sentence.

## Stdio form

`formsocial run mcp` bridges stdio to the HTTP endpoint using `FORMSOCIAL_MCP_URL` and `FORMSOCIAL_MCP_TOKEN` (`formsocial mcp` and `--mcp` are the same). Use it for programs that only start local commands. It lists its tools with no server running; calling one needs the server and the token. `formsocial run mcp --check` prints its name, version and tool count as one JSON line.
