# Manual: Settings

Settings (Mod+,, File > Settings..., or the titlebar's gear) has one section per area, in this order: General, Appearance, ElevenLabs, Accounts, Publishing, Agents, People, About. Some sections are the owner's only; members see what they may change.

Choices about this window (which screen opens, the look, the size) are kept on this computer or in this browser. Choices about FormSocial itself (publishing, agents, accounts, people, ElevenLabs) are kept by the server and apply to everyone. Keys, tokens and sign-in details are kept sealed: in the system keychain, or in FormSocial's encrypted key file, or on Android with a key held by the Android Keystore. FormSocial never shows a saved key again.

## General

| Group | What is in it |
| --- | --- |
| When FormSocial opens | **Home** or **Where I left off** (the last screen you used on this computer) |
| Server | The **Address**, **Data folder** and **Version** of the server. They come from `FORMSOCIAL_ADDR` and `FORMSOCIAL_DATA` when the server starts and cannot be changed here |
| Applications menu | Linux AppImage only: **Add to the applications menu (AppImage)** |
| Titlebar | Linux desktop app only: **Use the desktop's titlebar** |
| Reset | Clears everything kept in this browser or window for FormSocial (layout, look, last screen). Your posts and the server's settings are not touched |

## Appearance

**Theme** (every theme, and **Light or dark**), **Accent** (**Accent colour**, **Pick any colour**, **Accent strength**), and **Interface size** (75%, 90%, 100%, 110%, 125%, 150%, or **Custom** from 50 to 200%). View > Appearance and View > Zoom do the same.

## ElevenLabs

| Group | What is in it |
| --- | --- |
| API key | Paste the key from elevenlabs.io, **Save**. **Remove key** stops voice, sound and music until a key is added again (takes you made are kept). A key set by `ELEVENLABS_API_KEY` when the server started shows as such; a saved key wins over it |
| Your ElevenLabs account | **Plan**, **Credits** and when **Credits reset**, with **Ask ElevenLabs again** |
| Defaults | **Default voice**, **Speech model**, **Sound effects model**, **Music model** (leave empty to use FormSocial's), and how many can run **At the same time** |
| Voices and pronunciation | Re-read your voice library, and the **Brand pronunciation rules** |

## Accounts

**Your accounts**: each account with its platform, handle and state (Working, Not checked, Expired, Failed), **Edit** and **Delete**. **Add an account** asks for the **Platform**, the **Handle** (such as @yourname) and a **Name in FormSocial** (such as "Main brand account"). Sign-in details and Connect are on Publish's Accounts list ([[Manual-Publishing]]).

## Publishing

| Setting | What it does |
| --- | --- |
| Dry run every publish | FormSocial prepares every post and shows what would happen, but sends nothing to any platform |
| Let members publish | Off: only the owner can press Publish. Members can still write, voice and review |
| Run recipes at publish time | On by default: every 30 seconds, scheduled posts whose time has come start the recipes that wait for it |
| Let webhooks reach private addresses | Off by default: outgoing webhooks go only to public https addresses and this computer. On lets them reach your own network; leave it off unless you need it |
| Public address and Media links | The public https address platforms fetch media from, as the server was started with (`FORMSOCIAL_PUBLIC_URL`), and whether media links work |

## Agents

| Group | What is in it |
| --- | --- |
| Agent programs on this computer | Claude Code, Codex, OpenCode, Grok Build, Cursor, Antigravity and Ollama, each Installed, Installed, not signed in, or Missing; **Check which programs are installed** |
| Agents outside FormSocial | **They may make changes**: **Ask** (the default: outside agents can read; before they change anything a person picks Allowed here), **Allowed** (agents with a token can read and change posts, scripts, audio and renders as the person who made the token), **Blocked** (outside agents can only read) |
| Terminals | **Allow terminals when FormSocial is reached from another computer** (off) |
| Ollama | The **Model for the chat**, or why Ollama could not be reached |
| Assistant and providers | **Let the assistant answer in the chat**, the **Provider** (OpenCode, OpenCode Go, Anthropic, OpenAI, xAI, Google, OpenRouter, Ollama, LM Studio, or **Add your own provider** that speaks the OpenAI API), its **Address**, **Model** (**Models the provider offers**) and key. The chat uses it the next time the window opens or reloads |
| Connect an outside agent | **Make a token for an agent**: **Name it**, **Make token**, then copy it once. The token goes in the agent's `FORMSOCIAL_MCP_TOKEN` |
| What agents can do | Every tool, with **Find a tool**, marked Reads or Changes |

## People

**People who can sign in**: each person's **Name shown**, **Sign-in name** and role (Owner or Member). **Add a person** (owner only) with a **Password**.

## About

FormSocial's version, the copyright and licence (GPL-3.0-only), and the licences of the parts it ships.

## Related

[[User-Manual]] · [[Manual-Assistant-and-Agents]] · [[Manual-Publishing]]
