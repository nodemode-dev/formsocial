# Manual: Assistant and Agents

FormSocial works with AI agents in two ways. The **dock** inside the window runs terminals, agent programs such as Claude Code, and a chat. **Outside agents** started anywhere can use FormSocial's 69 tools over MCP with a token you make. An agent works as the person whose token it uses, and outside agents may only read until you allow changes.

## The dock

**Terminal and Agents** (Mod+J, the Agents menu or the titlebar) opens the dock at the bottom of the window; **Chat with an Agent** (Alt+Mod+J) opens it on the chat.

- **Tabs:** a shell, **Claude Code**, **Codex**, **OpenCode**, **Grok Build**, **Cursor**, **Antigravity** and **Ollama**. An agent started in a dock tab is already connected to FormSocial's tools for that tab, and the connection is taken out when the tab closes.
- **Install:** a program that is missing has an Install button in the dock, also Agents > Install > Claude Code, Codex, OpenCode, Grok Build, Cursor or Antigravity. It runs the maker's installer in a dock tab, and the program opens when it is done.
- **Chat:** answers through Claude Code, through Ollama (Settings, Agents, Ollama picks the model), or through the Assistant.
- On Windows the terminals run in the Windows pseudo console, which needs Windows 10 version 1809 or later.
- **The short tour** shows by itself only the first time the dock opens; **Skip** ends it. Settings, Agents, **Show agent dock tour again** brings it back.
- When FormSocial is reached from another computer, terminals are off unless the owner turns on Settings, Agents, Terminals, **Allow terminals when FormSocial is reached from another computer**. The chat still works.

## The Assistant

The Assistant lets the dock's chat answer through a language model provider you choose, working with FormSocial's own tools.

1. Settings, Agents, Assistant and providers (or Agents > **Assistant and Providers...**).
2. Turn on **Let the assistant answer in the chat**.
3. Pick the **Provider**: OpenCode, OpenCode Go, Anthropic, OpenAI, xAI, Google, OpenRouter, Ollama, LM Studio, or **Add your own provider** with its address (such as `https://example.com/v1`), model and key.
4. Pick the **Model** and save the key. The chat uses it the next time the window opens or reloads.

Keys are kept sealed and sent only to that provider.

## Outside agents

An agent program started outside FormSocial (Claude Code in your own terminal, Codex, Cursor, Antigravity) can use FormSocial's tools at the MCP address, which **Agents > Copy MCP Address** copies (the server's address plus `/mcp`).

1. Settings, Agents, **Connect an outside agent**: **Name it**, **Make token**, and copy the token once (it starts with `fsl_`).
2. Put it in the agent's environment as `FORMSOCIAL_MCP_TOKEN`, and the server address as `FORMSOCIAL_MCP_URL` (default `http://127.0.0.1:8790`).
3. Run `formsocial agents install` once in a terminal to add FormSocial to the agent programs it finds (Claude Code, Codex, Cursor, Antigravity); see [[Agents-and-MCP]].
4. Choose what they may do in Settings, Agents, Agents outside FormSocial: **Ask** (the default: they can read, and an agent that tries to change something tells you to pick Allowed), **Allowed**, or **Blocked**.

The Agents menu's Outside Agents items and Connect an Agent... are greyed out in v0.9.1; use Settings, Agents.

Tools that spend ElevenLabs credits, publish, or import are marked in Settings, Agents, What agents can do. Publishing tools do a dry run unless the agent asks for a real post.

## Related

[[User-Manual]] · [[Manual-Settings]] · [[Agents-and-MCP]]
