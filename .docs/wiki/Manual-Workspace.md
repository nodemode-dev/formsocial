# Manual: the Workspace

FormSocial's window has a titlebar with the menus and tools, a navigation list on the left, tabs for what you have open, the section in the middle, an inspector on the right, an optional dock at the bottom for terminals and agents, and a status bar.

## Signing in

- **Desktop app:** the window opens signed in. The first start makes the owner, named after your computer's user; there is no password to set.
- **Browser or a server:** the first person to open FormSocial uses **Create the owner** (a user name and a password of at least 10 characters). Everyone after that signs in with **Sign in**, with an account the owner made in Settings, People.

## The titlebar

From left to right: the FormSocial mark (goes to Home), the menus, the title of what is open, then the tools:

| Tool | Command |
| --- | --- |
| Undo, Redo | Greyed out in v0.9.1 (no command behind them) |
| Find a command | The command palette (Mod+K or Shift+Mod+P) |
| Chat with an agent | Opens the dock on its chat (Alt+Mod+J) |
| Terminal and agents | Shows or hides the dock (Mod+J) |
| Reviews waiting (bell) | The reviews that wait for you |
| Settings | Settings (Mod+,) |
| More tools | In a narrow window or at a large interface size, the tools that no longer fit fold in here |
| Request review | Asks for review of the open post (Shift+Mod+R) |
| Publish, and its arrow | Publish Now... (Shift+Mod+U); the arrow opens Preview..., Publish This Variant..., Schedule..., Accounts..., Check Accounts and Publish History |
| Your account | Change Password... (greyed out in v0.9.1), Settings..., Sign Out |

On Windows and Linux the desktop app's titlebar also has the window buttons; drag its empty part to move the window. On Linux, Settings, General, Titlebar, **Use the desktop's titlebar** lets the desktop draw it instead, with the menus in a row under it.

## Home

Home (Shift+Mod+H, or the FormSocial mark) greets you and shows what needs you: posts waiting for review, what is scheduled and what goes out today, what is out in the world, posts by state (Draft, In review, Approved, Scheduled, Published, Archived), your accounts and their state, and whether ElevenLabs is set up. **New post** starts one. With nothing set up yet it offers **Add an account** and **Open settings**.

Settings, General, **When FormSocial opens** chooses Home or **Where I left off**.

## Navigation, tabs and the inspector

- **Navigation** (left): Home, Posts, Audio, Review, Publish and Recipes. View > Show Navigation (Mod+B) hides it; Compact Navigation shows icons only. Drag its edge to resize (180 to 420 pixels; double-click goes back to 232), drag it far left to hide it, or use the arrow at the middle of the edge, which also brings it back.
- **Tabs:** each open post is a tab. Next Tab (Alt+Mod+Right), Previous Tab (Alt+Mod+Left), Close Tab (Alt+Mod+W), Close Other Tabs. A tab shows when its post is saving.
- **Inspector** (right): for an open post, its script, renders and reviews, with **Open in Audio** and **Open review**. View > Show Inspector (Alt+Mod+I). Drag its edge to resize.

## The command palette

Find a Command... (Mod+K or Shift+Mod+P) lists every command you can run now, with its shortcut. Type to filter, Arrow keys to move, Enter to run. Help > Keyboard Shortcuts (Mod+/) lists every shortcut.

## The status bar

Left: the connection to the server (Connected, or Server stopped), what is running (a job such as a voice-over or a render), and hints. Right: your ElevenLabs credits (click for Settings, ElevenLabs) and who you are signed in as.

## Look and size

- **Themes:** View > Appearance lists every theme; Accent and Theme... opens Settings, Appearance, with **Light or dark**, the **Accent colour** (or **Pick any colour**) and **Accent strength**. New users start on FORM-DARK with FormSocial's blue accent.
- **Interface size:** Settings, Appearance, Interface size (75 to 150%, or Custom from 50 to 200%), or View > Zoom In (Mod+=), Zoom Out (Mod+-), Actual Size (Mod+0). The desktop app keeps it between starts; a browser keeps it in that browser.
- **Reload Data** (View menu) reads everything from the server again.

## Related

[[User-Manual]] · [[Manual-Settings]] · [[Manual-Keyboard-Shortcuts]]
