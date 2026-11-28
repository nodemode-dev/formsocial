package youtube

import (
	"strconv"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func New() contract.Connector {
	return connector{}
}

var _ contract.OAuthConnector = connector{}

func (connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:    platform,
		Name:        connectorName,
		Mode:        connectorMode,
		Aspects:     []string{"9x16", "16x9"},
		Media:       []string{"video"},
		NeedsMedia:  true,
		NeedsPublic: false,
		OAuth:       true,
		Fields: []contract.CredentialField{
			{Name: fieldClientID, Label: "OAuth client ID", Help: "From Google Cloud, APIs and Services, Credentials, your OAuth client of type Web application.", Filled: filledByOwner},
			{Name: fieldSecret, Label: "OAuth client secret", Help: "Shown next to the client ID in Google Cloud.", Secret: true, Filled: filledByOwner},
			{Name: fieldRefresh, Label: "Refresh token", Help: "Filled in when you connect the account with Google.", Secret: true, Filled: filledByOAuth},
			{Name: fieldAccess, Label: "Access token", Help: "Filled in when you connect the account with Google. It is renewed by itself.", Secret: true, Filled: filledByOAuth},
			{Name: fieldExpiresAt, Label: "Access token expiry", Help: "Filled in when you connect the account with Google, in Unix seconds.", Filled: filledByOAuth},
		},
		Setup: "In Google Cloud, create a project, turn on the YouTube Data API v3, and create an OAuth client of type Web application. " +
			"Add the redirect address <server>/api/oauth/callback, using this server's public address. " +
			"On the OAuth consent screen, choose Internal if the channel's Google account is in your Google Workspace, otherwise publish the app In production. " +
			"Do not leave it in Testing: Google stops refresh tokens from a Testing app after 7 days and you would have to connect again every week. " +
			"FormSocial asks for the scopes " + scopeUpload + " (to upload) and " + scopeReadonly + " (to read the channel name). " +
			"Paste the client ID and secret here, then press Connect and sign in with the Google account that owns the channel. " +
			"Optional account settings: privacy (public, unlisted or private; private when not set) and category_id (a YouTube video category number). " +
			"The default quota allows " + strconv.Itoa(dailyUploads) + " uploads a day for the whole project. " +
			"Vertical or square videos up to three minutes become Shorts; 16:9 videos become normal videos.",
		Unverified: []string{
			"Whether youtube.upload alone allows channels.list with mine=true; FormSocial also asks for youtube.readonly to be safe.",
			"The watch address forms https://www.youtube.com/watch?v=ID and https://www.youtube.com/shorts/ID come from no official page fetched.",
			"Whether a 4:5 video becomes a Short; by the stated rule (taller than wide) it should.",
			"The time of day the upload quota resets; Google only says it is a daily quota.",
			"Whether PKCE (code_challenge) is accepted for Web application clients; Google documents it for installed apps.",
		},
	}
}
