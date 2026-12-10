# Security policy

## Supported versions

Security fixes go into the newest release. Please update before reporting, and check whether the problem is still there.

| Version | Supported |
| --- | --- |
| 0.5.x (latest release) | Yes |
| Anything older | No |

## Reporting a vulnerability

**Do not open a public issue for a security problem.** Use GitHub's private reporting instead: on the repository's **Security** tab, choose **Report a vulnerability**. Include what you found, the steps to reproduce it, the version and platform, and what an attacker could do with it.

You can expect an acknowledgement within a week. We will keep you informed while it is fixed and credit you in the release notes, unless you would rather not be named.

## What counts

FormSocial holds the keys to your social accounts, so what matters most is anything that could reach them or post in your name:

- **The server** listens on 127.0.0.1:8760 unless `FORMSOCIAL_ADDR` says otherwise, and every route needs a signed-in session except these, which are open by design: sign-in and first-run setup, the desktop app's one-time entry, incoming webhooks (each checked against its signature), the short-lived public links that let Instagram and Threads fetch a post's media, and `/healthz`. Reaching data or changing anything without a session through any route, one member acting as another, a member doing what only the owner may, or a web page you visit acting through your session is a vulnerability.
- **Stored secrets**: platform tokens, the ElevenLabs key and webhook secrets are sealed with the `secret.key` in the data folder. Any way to read one in the clear through the server, its logs, an export or an API answer is a vulnerability.
- **Publishing**: a post going out without its plan and a confirm, a dry run that posts, or a post going to an account other than the one chosen.
- **Agents**: an MCP token doing more than its kind allows, an outside agent changing anything before you choose Allowed in Settings, Agents, or a dock tab's token outliving its tab.
- **Webhooks**: an incoming hook accepted without a valid signature, or an outgoing one sent to an address you did not add.
- **Files**: an import, an upload or a connected folder that reads or writes outside the data folder and the folders you chose, or crashes the server.

Bugs that need someone to already control your computer or your server, or to run a modified build, are ordinary bugs: please open an issue for those.

## What FormSocial sends over the network

Only what you ask it to. It has no telemetry and no update check. It talks to a platform when you connect an account or publish to it, to ElevenLabs with your own key when you ask for a voice, a sound or music, to GitHub when a recipe watches a release, and to the address of a webhook you add. A request to any other address is a vulnerability.
