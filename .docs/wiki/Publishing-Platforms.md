# Publishing Platforms

Setup for each platform, taken from the connectors' own Setup texts, with the list of things to try first with a real account. Everything marked unconfirmed was not confirmed from the platform's official pages. Nothing was run against a real platform. Accounts are added by the owner under Settings, Accounts. See [[Publishing]] for the flow.

| Platform | Posting | Needs | Limit |
|---|---|---|---|
| X | compose link (free) or API (paid) | API mode: an X app, a connected account | 280, a link counts 23 |
| YouTube | API upload | Google Cloud OAuth client, a video | 5000, title 100 |
| Instagram | API, from a link | professional account, pasted token, public https address | 2200 |
| Threads | API, media from a link | Tester role, hand-made token, public https address for media | 500 |
| TikTok | hand-off only | a 9x16 video | 2200 |
| Reddit | API, text or link only | script app, username and password | title 300 |
| Discord | API through a webhook | a channel webhook address | 2000 |
| Bluesky | API | handle and app password | 300 |

## X

Compose mode needs nothing and is the default: FormSocial opens X's post box with the text and link filled in, and you attach the video and press Post. For API mode, in the X Developer Console create an app, turn on OAuth 2.0, choose Web App (with a client secret) or Native App (without), give it read and write permission, and add the callback `<your server>/api/oauth/callback` exactly as FormSocial is reached. Paste the Client ID (and secret), set the account's mode to `api`, then press Connect. X charges per request from credits bought in advance: $0.015 for a post and $0.200 for a post with a link, as X's pricing page listed on 27 November 2026 (one source). Unconfirmed: the token answer field names, the wording of duplicate and too-long errors, the post address form, the two-hour token life.

Try first: a compose post with a link; the sign-in and Check showing your own handle; a dry run, then one real text post without a link; one real 4x5 video post; a second post after two hours to prove the refresh.

## YouTube

In Google Cloud create a project, turn on the YouTube Data API v3 and create an OAuth client of type Web application with the redirect `<server>/api/oauth/callback`. On the consent screen choose Internal (Workspace) or publish the app In production; a Testing app loses its refresh token after 7 days. Paste the client ID and secret, press Connect and sign in with the Google account that owns the channel. Posts are private unless the account's `privacy` setting says public or unlisted. The default quota allows 100 uploads a day for the project. Vertical or square videos up to three minutes become Shorts. Unconfirmed: the watch and Shorts address forms, whether a 4x5 video becomes a Short, the quota reset time, PKCE for Web clients.

Try first: connect with the right consent screen and see a refresh token; Check shows the handle; a 9x16 post arrives private as a Short; a 16x9 post with privacy and category set; a day later, the token refreshed by itself.

## Instagram

No sign-in button. The account must be a professional (business or creator) account. At developers.facebook.com make an app with the Instagram use case ("API setup with Instagram business login"), give it `instagram_business_basic` and `instagram_business_content_publish`, press Generate token next to the account and paste it (it lasts 60 days; FormSocial renews it when 10 or fewer days are left, and a token not renewed in time cannot be renewed). Leave the account ID empty and press Check to fill it. Set `FORMSOCIAL_PUBLIC_URL` to the https address. Images must be JPEG between 4:5 and 1.91:1; videos go out as Reels, 9x16 fits best; links in captions are not clickable. FormSocial stops at 50 posts a day because Meta gives 100 in one place and 50 in another. Unconfirmed: whether a Live-mode app with Standard Access posts publicly without App Review, the exact text of a failed container's status, whether a pending post can be finished after the 30-minute link has run out.

Try first: with the app in the mode you intend to use, publish one 4x5 JPEG and open it from an Instagram account with no role on the app; a 9x16 Reel within 5 minutes; the real shape of the daily limit answer.

## Threads

No sign-in button. Make an app with the Threads use case and `threads_basic` and `threads_content_publish`, add the Threads account as a Threads Tester and accept the invitation, add an https page you control to the valid redirect addresses, authorize in a browser to get a one-time code, swap it for a one-hour token, then for a 60-day token (the full steps, with addresses, are in the account's Setup text). Paste the 60-day token; Check fills the user ID. Media needs `FORMSOCIAL_PUBLIC_URL`; text posts do not. Posts are at most 500 characters, at most 5 links, 250 posts a day. Unconfirmed: whether Tester posts from an unpublished app are public, which host Meta wants (`graph.threads.net` is used; `FORMSOCIAL_THREADS_API_BASE` changes it), the scope separator, which characters count as emoji.

Try first: one text post as the Tester and open it in a browser that is not signed in; that the hand-made token steps give a working 60-day token.

## TikTok

FormSocial does not post to TikTok. TikTok keeps posts from an unaudited app private, and its audit rules do not accept a tool that only uploads to accounts your own team manages. FormSocial prepares the caption and the 9x16 video and gives the steps: download the video, open TikTok's upload page, attach it, paste the caption, post. Unconfirmed: the upload page address (`https://www.tiktok.com/upload`; `https://www.tiktok.com/tiktokstudio/upload` may be the current one) and whether TikTok's draft flow is allowed for an internal tool. The account needs its handle added.

## Reddit

Signed in as the posting account, open `https://www.reddit.com/prefs/apps`, create an app of type script with any redirect address, and paste the app id and secret with the username and password. The account must be a developer of the app. Reddit's help center says its Data API needs a sign-up for non-commercial use and permission for commercial use: register as its pages ask. Account settings: `subreddit` (needed: there is no default, and a publish without one is refused) and `flair_id` if the subreddit needs flair. Reddit's documented API has no way to upload a video or picture for a post, so posts are text or link only; with public links on, a link to the clip is added to text posts. Unconfirmed: whether this use needs approval, the answer and error shapes, the body limit, password sign-in with two-factor login.

Try first: finish whatever sign-up Reddit asks and run Check; one text post and one link post to your own subreddit; if flair is required, see the real error without `flair_id`.

## Discord

In the server, open the channel's settings (you need Manage Webhooks), then Integrations, Webhooks, New Webhook, and Copy Webhook URL. Paste it as the account's webhook address. Posts appear under the webhook's name and cannot ping everyone, here, roles or people. Files up to 20 MiB are attached; larger ones are left out or replaced by a link when public links are on. Forum channels are not supported. Unconfirmed: larger limits in boosted servers, whether an MP4 plays inline, the message link form.

Try first: Check, then a text post containing "@everyone" to confirm nobody is pinged; the 4x5 clip to see if it plays inline.

## Bluesky

Make an app password in Bluesky under Settings, Privacy and security, App passwords; never use the main password. Add the handle (or email) and the app password. The optional account setting `service` names a different host. Pictures are limited to 2 MB. Unconfirmed: the video path most of all (facet and embed shapes, the already-exists answer, duration and daily limits), the expired-token signal, and the default host.

Try first: Check returns the handle; a text post with a link and a hashtag, both clickable; a 4x5 picture under 2 MB, then one over; a 9x16 video on an account with a verified email.

## Related

[[Publishing]] · [[Deploying-on-a-Private-Server]]
