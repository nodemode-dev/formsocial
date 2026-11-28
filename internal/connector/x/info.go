package x

import "github.com/nodemode-dev/formsocial/internal/contract"

func (c *Connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:   "x",
		Name:       "X",
		Mode:       "Two ways to post. Compose (free, the default): FormSocial opens the X post box with the text filled in, and you attach the video and press Post yourself. API (paid per post): FormSocial uploads the video and posts for you. Set the account's mode to \"api\" to use it.",
		Aspects:    []string{"16x9", "4x5", "9x16"},
		Media:      []string{"video/mp4", "image/jpeg", "image/png", "image/gif", "image/webp"},
		NeedsMedia: false,
		OAuth:      true,
		Fields: []contract.CredentialField{
			{Name: "client_id", Label: "Client ID", Help: "From your app's Keys and tokens page in the X Developer Console (OAuth 2.0 Client ID)."},
			{Name: "client_secret", Label: "Client secret", Help: "Only for a confidential app (Web App). Leave empty for a public app (Native App or Single page App).", Secret: true},
			{Name: "access_token", Label: "Access token", Help: "Filled in when you press Connect and approve FormSocial on X.", Secret: true, Filled: "oauth"},
			{Name: "refresh_token", Label: "Refresh token", Help: "Filled in when you press Connect. FormSocial uses it to stay signed in.", Secret: true, Filled: "oauth"},
			{Name: "expires_at", Label: "Access token expires", Help: "Filled in when you press Connect. Time the access token runs out, in Unix milliseconds.", Filled: "oauth"},
		},
		Setup: "Compose mode needs nothing: leave the account's mode empty or set it to \"compose\". For API mode: in the X Developer Console (console.x.com) create an app, open its user authentication settings, turn on OAuth 2.0, choose the app type (Web App for a confidential client with a client secret, or Native App for a public client without one), give it Read and write permission, and add the callback address <your server>/api/oauth/callback exactly as FormSocial is reached (for example https://social.example.com/api/oauth/callback). FormSocial asks for the scopes tweet.read, tweet.write, users.read, media.write and offline.access. Copy the OAuth 2.0 Client ID (and Client secret, for a Web App) into this account, set mode to \"api\", then press Connect. X charges per request from credits you buy in advance in the Developer Console: $0.015 for a post, $0.200 for a post that contains a link, as X's pricing page listed on 27 November 2026. No price for media upload is listed. A spending limit you set in the console can block posts.",
		Unverified: []string{
			"Token answer field names (access_token, refresh_token, expires_in): X's pages show the token requests but no example answer, so FormSocial uses the standard OAuth 2.0 names.",
			"Sending client_id in the body together with Basic auth for a confidential app: X's example for confidential apps leaves client_id out, so FormSocial leaves it out when a client secret is set.",
			"The answer body of the APPEND step is not documented; FormSocial only checks the status code.",
			"The reason X gives when video processing fails: the STATUS page lists no error field, so FormSocial reads processing_info.error.message and the errors list when present.",
			"How X words a duplicate post, a text that is too long, or an account without credits: none is documented; FormSocial matches the words in X's error answer and the 402 status.",
			"The post address https://x.com/<handle>/status/<id> is not on the pages read.",
			"The media.write and offline.access scopes and the two hour token life come from a single X page.",
			"The upload endpoints live on api.x.com in X's examples; there is no separate upload host.",
			"Whether X lets an app post to its own owner's account without review is not stated.",
		},
	}
}
