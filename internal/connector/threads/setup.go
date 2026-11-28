package threads

const setupText = `FormSocial has no Threads sign-in button in this version. You make a token yourself and paste it here.

1. At developers.facebook.com create an app with the Threads use case. Give it the permissions threads_basic and threads_content_publish.
2. In the App Dashboard open App roles, then Roles, click Add People and choose Threads Tester. Invite the Threads account (@nodemode.ai).
3. Sign in to Threads as that account, open Account Settings, then Website permissions, and accept the invitation.
4. In the app's Threads settings, add an https page you control to the valid OAuth redirect addresses. Note the app ID and the Threads app secret (App settings, then Basic).
5. In a browser signed in to Threads, open https://threads.com/oauth/authorize?client_id=APP_ID&redirect_uri=YOUR_PAGE&scope=threads_basic,threads_content_publish&response_type=code and allow it. You land on your page with code=... in the address bar. Copy that code; it works once, for one hour.
6. Swap the code for a one-hour token: send a POST to https://graph.threads.com/oauth/access_token with client_id, client_secret, grant_type=authorization_code, code, and the same redirect_uri.
7. Swap that for a 60-day token: open https://graph.threads.net/access_token?grant_type=th_exchange_token&client_secret=APP_SECRET&access_token=ONE_HOUR_TOKEN.
8. Paste the 60-day token as Access token. Leave Threads user ID empty and press Check, which fills it in.
9. Set FORMSOCIAL_PUBLIC_URL to the public https address of FormSocial. Threads fetches each image and video from that address. Text posts do not need it.
10. FormSocial renews the token when 10 days or fewer are left, each time the account is checked or used. A token not renewed within its 60 days stops working; then repeat steps 5 to 8.

About app mode: as a Threads Tester, the account can post through the app without App Review while the app stays unpublished (Development mode). Meta does not say whether those posts are public. Meta's general rule is that Development-mode content is seen only by people with a role on the app. Make one test post and open it from a browser that is not signed in. If you can see it, the app can stay in Development mode. If not, the app needs App Review and must be published before posts are public.

Posts are at most 500 characters, and each emoji counts as several. At most 5 links. A link on a text post is attached as a link preview; with an image or video it goes at the end of the text. Threads allows 250 posts a day.`

var unverified = []string{
	"Whether posts made by a Threads Tester through an unpublished (Development mode) app are publicly visible. Meta gives no Threads-specific answer; test one post first.",
	"Meta's pages use both graph.threads.net (posting, token renewal) and graph.threads.com (profile, code exchange). FormSocial uses graph.threads.net; set FORMSOCIAL_THREADS_API_BASE if that changes.",
	"No way to make a Threads token in the App Dashboard was found, so the setup uses the sign-in window and the code exchange by hand. The scope list separator (a comma) is not stated.",
	"The publishing limit answer is shown only in part; FormSocial reads it both inside a data list and flat.",
	"The permalink field of a Threads post is listed but not described.",
	"Which characters count as emoji for the 500 limit is not listed; FormSocial counts the common emoji blocks by their UTF-8 length.",
}
