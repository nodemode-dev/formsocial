# Changelog

Every release of FormSocial, newest first. Each section is the release notes formcompiler publishes: what changed for the person using the app, then what changed for developers. Earlier versions are in `.docs/wiki/Releases.md`.

## 0.6.0

FormSocial for Windows.

For the person using it:

- FormSocial installs on Windows 10 and 11 with its own installer, or runs from a portable zip without installing. The server runs inside the app and keeps your data in the FormSocial folder in your user folder, as on a Mac.
- On Windows the agent dock's terminals and agent programs are off, with a sentence saying so; its Ollama chat works. Everything else is the same as on macOS and Linux.

For developers:

- `./build_app` runs in Git Bash on Windows: it compiles `bin/formsocial.exe`, and `tools/build_desktop` names the sidecar `formsocial-server-<triple>.exe`, asks Rust for the MSVC toolchain and bundles an NSIS installer.
- The desktop shell passes the computer's PATH to the server unchanged on Windows; splitting it on ':' as on macOS and Linux would have broken it.
- formcompiler builds `windows-x64` with the portable zip on.

## 0.5.1

The README and the community files for a released app. Nothing in the app changed.

For developers:

- The README has the Form family layout: the icon for dark and light, the release badge, Download through formai.tools for macOS and Linux, a hero and four features with dark and light screens, and the family's sections through Maintainers and License.
- CODE_OF_CONDUCT.md, CONTRIBUTING.md (what CI runs, the folders, the rules) and SECURITY.md (supported versions, the routes open without a sign-in, how secrets, publishing, agents, webhooks and files are kept), and `.github/CODEOWNERS` naming both owners.

## 0.5.0

FormSocial's first public release: social posts for your own accounts, with the owners' icon.

For the person using it:

- Nothing is built in for any brand. Each platform card shows the account you connect and nothing before it; the setup steps for Instagram, Threads and TikTok no longer name another company's accounts.
- Reddit posts only to the subreddit you set on the account. Without one, a publish (a dry run too) stops and says to set it, instead of going to a default.
- The pronunciation rules start empty; add your own brand names in Audio, Brand pronunciation.
- An X post kit takes each text's link from its app's `url` in the kit; an app without one gets a warning in the import report and no link.
- FormSocial has its final icon, a paper plane drawn as a pink to violet ribbon, in the app, the window, the splash and the favicon.

For developers:

- `build_app` and `tools/build_desktop` take `--config FILE` and pass it to `tauri build`, so formcompiler builds FormSocial for macOS and Linux x64; `.github/workflows/ci.yml` runs the TypeScript check, the web build, gofmt, go vet and a version check.
- The `formsocial-harness` sub-skill `import-formai` is now `import-posts`, for a person's own posts folder, scripts and post kit; the agent manifest and `internal/agentkit/manifest.go` follow.
- The docs, the agent dock's note and the MCP server's instructions describe a self-hosted app for one person or a small team.
