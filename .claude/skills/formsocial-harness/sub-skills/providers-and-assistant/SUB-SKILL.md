---
name: providers-and-assistant
description: "FormSocial's assistant and its language model providers: OpenCode, OpenCode Go, Anthropic, OpenAI, xAI, Google, OpenRouter, Ollama, LM Studio and a provider of the person's own. Use when the person asks which model answers the chat, how to turn the assistant on, how to add a key or their own OpenAI-compatible provider, or why the chat says the assistant is off."
---

# Providers and the assistant

## What it is

The chat in FormSocial's agent panel can answer through a language model provider instead of Claude Code or a local Ollama. It works through the same FormSocial tools an MCP agent uses, as the person who is signed in. It is off until the person turns it on.

## Where it is set

Settings, Agents, Assistant and providers (also Agents, Assistant and Providers in the menus):

- the switch that lets the assistant answer in the chat;
- the provider: every preset is listed, plus any of the person's own;
- the address (editable for Ollama, LM Studio and the person's own providers), the model (typed, or picked after Show models) and the key.

Keys are kept in the system keychain, or in an encrypted file whose key lives apart from it when there is no keychain, and on Android under an Android Keystore key. A key is sent only to its provider's address and is never shown again.

## What an agent may do

- Explain the setting and where it is. Do not ask the person to paste a key into the chat; they type it into Settings.
- An agent cannot change the providers setting through MCP: there is no tool for it. Say so and point to Settings.

## What the chat's sentences mean

| The chat says | Meaning | What to do |
| --- | --- | --- |
| The assistant is off | The switch is off | Turn it on in Settings, Agents |
| No provider is chosen | No provider picked | Pick one in Settings, Agents |
| has no model chosen | The provider has no model | Show models, pick one |
| the provider answered 401 | The key is missing or wrong | Save the key again |
| could not be reached | Wrong address or the server is down | Check the address; for Ollama start `ollama serve` |

OpenCode's GPT models answer on its Responses endpoint, its Anthropic models on Messages and the rest on chat completions; FormSocial picks this from OpenCode's model list.
