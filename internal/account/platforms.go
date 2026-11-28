package account

import "github.com/nodemode-dev/formsocial/internal/contract"

type Field struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Help  string `json:"help"`
}

type platformInfo struct {
	spec   contract.PlatformSpec
	fields []Field
	note   string
}

var platforms = []platformInfo{
	{
		spec: contract.PlatformSpec{ID: "x", Name: "X", TextLimit: 280, LinkCost: 23, Aspects: []string{}, Handle: "@nodemode_ai", URL: "https://x.com/nodemode_ai", Posting: "api or compose link"},
		fields: []Field{
			{"client_id", "Client ID", "Copy this from your app in the X developer console."},
			{"client_secret", "Client secret", "Copy this from the same app. Leave it empty if your app has none."},
			{"access_token", "Access token", "The token you get after you sign in to your app with the scopes tweet.read, tweet.write, users.read and media.write."},
			{"refresh_token", "Refresh token", "Given only when the offline.access scope was asked for. It lets the app renew the access token."},
		},
	},
	{
		spec: contract.PlatformSpec{ID: "youtube", Name: "YouTube", TextLimit: 5000, Aspects: []string{}, Handle: "@GetFormAI", URL: "https://www.youtube.com/@GetFormAI", Posting: "api"},
		fields: []Field{
			{"client_id", "Client ID", "Copy this from your OAuth client in the Google Cloud console."},
			{"client_secret", "Client secret", "Copy this from the same OAuth client."},
			{"refresh_token", "Refresh token", "Given after you sign in with the youtube.upload scope. Set the consent screen to In production so it does not run out after 7 days."},
		},
	},
	{
		spec: contract.PlatformSpec{ID: "discord", Name: "Discord", TextLimit: 2000, Aspects: []string{}, URL: "https://discord.gg/uXqSJevSd", Posting: "channel webhook"},
		fields: []Field{
			{"webhook_url", "Webhook address", "In Discord open the channel settings, then Integrations, then Webhooks, and copy the webhook address."},
		},
	},
	{
		spec: contract.PlatformSpec{ID: "instagram", Name: "Instagram", TextLimit: 2200, Aspects: []string{}, Handle: "nodemode.ai", URL: "https://www.instagram.com/nodemode.ai/", Posting: "api, needs a public address"},
		fields: []Field{
			{"access_token", "Access token", "A long-lived token for a professional Instagram account with the instagram_business_content_publish permission. It lasts 60 days."},
			{"user_id", "Instagram account ID", "The numeric ID of the professional account the token belongs to."},
		},
	},
	{
		spec: contract.PlatformSpec{ID: "threads", Name: "Threads", TextLimit: 500, Aspects: []string{}, Handle: "@nodemode.ai", URL: "https://www.threads.com/@nodemode.ai", Posting: "api, needs a public address"},
		fields: []Field{
			{"access_token", "Access token", "A long-lived token with the threads_basic and threads_content_publish permissions. It lasts 60 days and must be renewed before then."},
			{"user_id", "Threads user ID", "The numeric ID of the account the token belongs to."},
		},
	},
	{
		spec:   contract.PlatformSpec{ID: "reddit", Name: "Reddit", TextLimit: 40000, Aspects: []string{}, Handle: "r/FormAI", URL: "https://www.reddit.com/r/FormAI/", Posting: "api"},
		fields: []Field{},
		note:   "not researched yet",
	},
	{
		spec:   contract.PlatformSpec{ID: "tiktok", Name: "TikTok", TextLimit: 2200, Aspects: []string{}, Handle: "@nodemode_ai", URL: "https://www.tiktok.com/@nodemode_ai", Posting: "hand-off only"},
		fields: []Field{},
		note:   "not researched yet",
	},
	{
		spec: contract.PlatformSpec{ID: "bluesky", Name: "Bluesky", TextLimit: 300, Aspects: []string{}, Posting: "api"},
		fields: []Field{
			{"identifier", "Handle", "Your Bluesky handle, for example name.bsky.social."},
			{"app_password", "App password", "Make one in Bluesky under Settings, then Privacy and security, then App passwords. Do not use your main password."},
		},
	},
}

func lookup(id string) (platformInfo, bool) {
	for _, p := range platforms {
		if p.spec.ID == id {
			return p, true
		}
	}
	return platformInfo{}, false
}

func specs() []contract.PlatformSpec {
	out := make([]contract.PlatformSpec, len(platforms))
	for i, p := range platforms {
		out[i] = p.spec
	}
	return out
}
