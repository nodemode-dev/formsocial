package youtube

import (
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	platform        = "youtube"
	scopeUpload     = "https://www.googleapis.com/auth/youtube.upload"
	scopeReadonly   = "https://www.googleapis.com/auth/youtube.readonly"
	titleLimit      = 100
	descLimit       = 5000
	shortsMaxMS     = 180000
	maxRetries      = 5
	dailyUploads    = 100
	refreshMargin   = 120
	defaultPrivacy  = "private"
	chunkUnit       = 256 * 1024
	chunkMax        = 16 * 1024 * 1024
	targetChunks    = 8
	firstBackoff    = 500 * time.Millisecond
	defaultAPI      = "https://www.googleapis.com"
	defaultUpload   = "https://www.googleapis.com"
	defaultAuth     = "https://accounts.google.com"
	defaultToken    = "https://oauth2.googleapis.com"
	pathChannels    = "/youtube/v3/channels"
	pathUpload      = "/upload/youtube/v3/videos"
	pathAuthorize   = "/o/oauth2/v2/auth"
	pathToken       = "/token"
	watchPrefix     = "https://www.youtube.com/watch?v="
	shortsPrefix    = "https://www.youtube.com/shorts/"
	fieldClientID   = "client_id"
	fieldSecret     = "client_secret"
	fieldRefresh    = "refresh_token"
	fieldAccess     = "access_token"
	fieldExpiresAt  = "expires_at"
	metaPrivacy     = "privacy"
	metaCategoryID  = "category_id"
	filledByOwner   = "owner"
	filledByOAuth   = "oauth"
	connectorMode   = "api"
	connectorName   = "YouTube"
	defaultTimeout  = 10 * time.Minute
	maxErrorBodyLen = 64 * 1024
)

type connector struct{}

func base(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return strings.TrimRight(v, "/")
	}
	return fallback
}

func apiBase() string    { return base("FORMSOCIAL_YOUTUBE_API_BASE", defaultAPI) }
func uploadBase() string { return base("FORMSOCIAL_YOUTUBE_UPLOAD_BASE", defaultUpload) }
func authBase() string   { return base("FORMSOCIAL_GOOGLE_AUTH_BASE", defaultAuth) }
func tokenBase() string  { return base("FORMSOCIAL_GOOGLE_TOKEN_BASE", defaultToken) }

func httpClient(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{Timeout: defaultTimeout}
}
