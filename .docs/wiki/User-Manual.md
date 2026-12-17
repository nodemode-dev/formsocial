# User Manual

This is the FormSocial user manual: how to write social posts, give their videos a voice-over, get them reviewed and publish them to your own accounts, written for the person using FormSocial rather than for a developer. Every label here is checked against the menus and commands in the code for v0.9.1. FormSocial has no separate manual file in the repository; these pages are the manual.

On a Mac, read **Mod** as Cmd; on Windows, Linux and Android, as Ctrl. **Alt** is Option on a Mac.

## The parts of FormSocial

| Section | Key | What you do there | Page |
| --- | --- | --- | --- |
| Home | Shift+Mod+H | See what waits for you, what is scheduled, what is out, and start a post | [[Manual-Workspace]] |
| Posts | Alt+Mod+1 | Write a post, its text for each platform (variants), attach clips and pictures | [[Manual-Posts]] |
| Audio | Alt+Mod+2 | Script, voice-over, sound effects, music, mix and render | [[Manual-Audio]] |
| Review | Alt+Mod+3 | Ask for review, approve, request changes, comment | [[Manual-Review]] |
| Publish | Alt+Mod+4 | What is ready, accounts, publish, hand-offs, history | [[Manual-Publishing]] |
| Recipes | Alt+Mod+5 | Automations and webhooks | [[Manual-Recipes-and-Webhooks]] |

## The menus

| Menu | What is in it |
| --- | --- |
| File | Home, New Post, New Post from Script..., Open Post..., Connect a Folder..., Import..., Close Tab, Close Other Tabs, Duplicate Post, Save Version, Export (Post as JSON, Captions as Text, Audio as WAV, Audio as MP3, Video as MP4), Settings..., Sign Out |
| Edit | Undo, Redo, Cut, Copy, Paste, Select All, Find in Post, Find Posts, Archive Post, Delete Post... |
| View | Home and the five sections, Show Navigation, Show Inspector, Compact Navigation, Next Tab, Previous Tab, Zoom In, Zoom Out, Actual Size, Find a Command..., Reload Data, Appearance (every theme, then Accent and Theme...) |
| Post | New Variant, Duplicate Variant, Delete Variant, Platforms..., Check Lengths, Request Review, Approve, Request Changes, Withdraw Review, Add Comment, Next Comment, Resolve Comment, Schedule..., Unschedule, Archive Post, Restore |
| Audio | Set Script Back to Draft, Approve Script, Voice This Beat, Voice All Beats, Try Again, Choose Take..., Add Sound Effect..., Add Music..., Mix..., Render Every Size, Voices..., Pronunciation Dictionary..., ElevenLabs Credits |
| Publish | Preview..., Publish Now..., Publish This Variant..., Schedule..., Accounts..., Check Accounts, Publish History |
| Agents | Chat with an Agent, Claude Code, Terminal and Agents, New Terminal, Agent Activity, Assistant and Providers..., Install (Claude Code, Codex, OpenCode, Grok Build, Cursor, Antigravity), Outside Agents (Ask, Allowed, Blocked), Connect an Agent..., Copy MCP Address |
| Window | Minimize, Maximize or Restore, Show Navigation, Show Inspector, Terminal and Agents, Next Tab, Previous Tab, Use the Desktop's Titlebar (Linux) |
| Help | FormSocial Help, Keyboard Shortcuts, What Changed, Report a Problem..., About FormSocial |

A command is greyed out when it does not apply where you are: most Post, Audio and Review commands need that section open, or a post open in it.

**Known gap in v0.9.1:** these menu items are shown but always greyed out, because no command is behind them yet: File > New Post from Script..., File > Export > Audio as WAV, Audio as MP3 and Video as MP4, Edit > Undo, Redo and Find in Post (and the titlebar's Undo and Redo buttons), Agents > Claude Code, New Terminal, Agent Activity, Outside Agents (Ask, Allowed, Blocked) and Connect an Agent..., Help > FormSocial Help, What Changed and Report a Problem..., and Change Password... in the account menu. What they would do is reachable elsewhere: renders download from Audio's Renders list, the dock's own tabs open Claude Code and new terminals, the outside-agent choice and tokens are in Settings, Agents, and help is in these pages.

On macOS the desktop app puts the menus in the Mac's menu bar only. On Windows and Linux they are in FormSocial's own titlebar. On Android they are in one row at the top.

## Pages of this manual

- [[Manual-Workspace]]: the window, Home, tabs, the inspector, the command palette, the status bar, themes and size
- [[Manual-Posts]]: posts, variants, clips and pictures, importing and connected folders, exports
- [[Manual-Audio]]: scripts and beats, voices, takes, sound effects, music, the mix and renders
- [[Manual-Review]]: asking for review, deciding, comments, the review file
- [[Manual-Publishing]]: accounts, dry runs, publishing, scheduling, hand-offs, history
- [[Manual-Recipes-and-Webhooks]]: recipes, runs, outgoing and incoming hooks
- [[Manual-Settings]]: every Settings section
- [[Manual-Assistant-and-Agents]]: the dock, Claude Code and other agent programs, the Assistant, outside agents and tokens
- [[Manual-Android-and-Touch]]: the Android app
- [[Manual-Keyboard-Shortcuts]]: every shortcut

## Common tasks

**Write a post and publish it to X**
1. New Post (Alt+Mod+N), give it a title, Create post.
2. In the post, add a variant for X and write the text; the count shows against X's limit.
3. Attach a clip from the media library or drop a file on the post.
4. Request review (Shift+Mod+R) and have the reviewer Approve it (Shift+Mod+A). Only an approved or scheduled post can really be published.
5. Publish (Shift+Mod+U): FormSocial shows what each platform would get, then posts. X without the paid API is a hand-off: copy the text, open the compose link and post it yourself.

**Give a clip a voice-over**
1. Open Audio, pick the post's script (import one or write the beats).
2. Pick a voice, then Voice the whole script (Shift+Mod+Enter) or one beat (Mod+Enter).
3. Choose a take for each beat, add music if you like, open Mix... to set the levels.
4. Render Every Size (Shift+Mod+E). The rendered videos are what Publish sends.

**Try everything without posting**
1. Settings, Publishing, turn on Dry run every publish. Every publish then shows what would happen and sends nothing.

**Bring in posts you already have**
1. File > Connect a Folder... (or Import..., Mod+I), choose Social posts folder, then the folder, and keep Keep it in sync on.
