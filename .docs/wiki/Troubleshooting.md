# Troubleshooting

Real failure modes, from the CHANGELOG, the HASHOUT logs and the messages in the code, each with its fix.

## Starting and signing in

| Symptom | Cause | Fix |
| --- | --- | --- |
| "FormSocial could not reach its server. Start it with ./formsocial, then reload this page." | The server is not running (from source, the dev client runs without it) | Start `./formsocial` (or `formsocial.bat`), then reload |
| `./formsocial` stops: "the web client packages are missing" | `web/node_modules` is missing | Run `./formsocial_oc_install` (on Windows `cd web && npm install`) |
| Agents set up before v0.7.0 cannot reach FormSocial | The server moved from port 8760 to 8790 in v0.7.0 so FormSocial and FormNET can run together | Remove the `formsocial` entry from each agent's settings and run `formsocial agents install` again, or set `FORMSOCIAL_MCP_URL` to http://127.0.0.1:8790 |
| The status bar reads "Server stopped" | The server exited (in the desktop app, its sidecar) | Restart the app; from source, restart `./formsocial` |
| Stored keys "cannot be read" after moving to a new computer | Since v0.9.0 secrets are in the keychain or in `secrets.sealed` with its key in the config folder, not in the data folder | Copy the key folder too (see [[Getting-Started]]), or enter the keys again |
| On Android, the app does not start and names a key error | The Keystore key cannot unwrap the data key | Clearing the app's storage starts over; saved keys and sign-ins are lost |

## Agents and the dock

| Symptom | Cause | Fix |
| --- | --- | --- |
| An outside agent's change is refused with a sentence about outside agents | Settings, Agents, Agents outside FormSocial is Ask (the default) or Blocked | Pick Allowed there, then ask the agent again |
| Terminals are missing when FormSocial is opened from another computer | Terminals need a local request unless the owner allows them | Settings, Agents, Terminals, Allow terminals when FormSocial is reached from another computer |
| Terminals do not start on Windows | ConPTY needs Windows 10 version 1809 or later (terminals work on Windows since v0.8.0) | Update Windows |
| A Claude Code first prompt or a multi-line prompt arrived broken on Windows | Fixed in v0.7.0 and v0.8.0 | Update |
| The chat ignores a provider change | The dock picks the chat (Assistant, else Claude Code, else Ollama) when it mounts | Reload the window after changing Settings, Agents |
| "Ollama could not be reached" or "Ollama gave no models" | Ollama is not running at `FORMSOCIAL_OLLAMA`, or has no model | Start Ollama, `ollama pull` a model |
| Many menu items are greyed out | Some only work in their section or with a post open; and in v0.9.1 some menu items have no command behind them yet ([[User-Manual]] lists them) | Open the section or the post; for the listed ones use the other route the manual gives |

## Audio and rendering

| Symptom | Cause | Fix |
| --- | --- | --- |
| Generate buttons say to add a key | No ElevenLabs key | Settings, ElevenLabs, paste and save the key |
| Mixing or rendering fails at once | ffmpeg or ffprobe is not on the server's PATH | Install them, or set `FORMSOCIAL_FFMPEG` and `FORMSOCIAL_FFPROBE`; the desktop app on Windows uses the computer's PATH as it is |
| An Android build says mixing and rendering are not in it | Built without FFmpeg (`FORMAI_ANDROID_ALLOW_MISSING_BINARIES=1`) | Fixed in v0.9.1: the build takes `ffmpeg-7.1.5-3` with its pins |
| A take overruns its window | The line is too long for its time even after the faster re-reads | Shorten the line, or widen the beat |

## Publishing

| Symptom | Cause | Fix |
| --- | --- | --- |
| Instagram or Threads: the plan says a public address is needed | They fetch media by link | Set `FORMSOCIAL_PUBLIC_URL` to a public https address ([[Deploying-on-a-Private-Server]]) |
| A publish stays Pending | The platform is still processing a video; no step finishes it on its own | Look at the account on the platform before posting again |
| X or YouTube Connect: "The browser blocked the new tab" | Pop-ups are blocked | Allow pop-ups for FormSocial and press Connect again |
| An account shows Expired | The platform refused the sign-in | Edit its sign-in details or Connect again, then Check |
| A scheduled post did not go out | The built-in publish-time recipe is off, or Run recipes at publish time is off, or the server was not running | Turn on the recipe in Recipes and the setting in Settings, Publishing |
| Nothing is posted anywhere | Settings, Publishing, Dry run every publish is on | Turn it off |

## Desktop builds

| Symptom | Cause | Fix |
| --- | --- | --- |
| The Linux AppImage crashed at start on Wayland | Bundled Wayland libraries older than the system's EGL driver | Fixed in v0.7.0; `FORMSOCIAL_BUNDLED_WAYLAND=1` keeps the bundled ones |
| The Windows installer stopped on a file in use | A running `formsocial-server.exe` | Fixed in v0.7.0: the installer stops it first |
| The title bar's buttons were cut off in a narrow window | Fixed in v0.8.0 | Update; tools fold into More tools |
| CI fails "bin/formsocial says ... but web/package.json says ..." | A version site was missed | Bump every site on [[Releases]] |
| `setup/build_android` stopped at step 3 (FFmpeg) in the first formai-build run | Release 7.1.5-2 had no Android build and the pins file was empty | Fixed in v0.9.1 |

## Related

[[Getting-Started]] · [[Development-Workflow]] · [[Android]] · [[Agents-and-MCP]]
