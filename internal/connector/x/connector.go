package x

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	defaultAPIBase    = "https://api.x.com"
	defaultUploadBase = "https://api.x.com"
	defaultAuthorize  = "https://x.com/i/oauth2/authorize"
	defaultToken      = "https://api.x.com/2/oauth2/token"
	scopes            = "tweet.read tweet.write users.read media.write offline.access"
	modeCompose       = "compose"
	modeAPI           = "api"
	textLimit         = 280
)

type Connector struct {
	apiBase      string
	uploadBase   string
	authorizeURL string
	tokenURL     string
	chunkSize    int64
	pollLimit    time.Duration
	now          func() time.Time
}

func newConnector() *Connector {
	c := &Connector{
		apiBase:      envOr("FORMSOCIAL_X_API_BASE", defaultAPIBase),
		uploadBase:   envOr("FORMSOCIAL_X_UPLOAD_BASE", defaultUploadBase),
		authorizeURL: defaultAuthorize,
		tokenURL:     defaultToken,
		chunkSize:    4 << 20,
		pollLimit:    3 * time.Minute,
		now:          time.Now,
	}
	if b := strings.TrimRight(os.Getenv("FORMSOCIAL_X_AUTH_BASE"), "/"); b != "" {
		c.authorizeURL = b + "/i/oauth2/authorize"
		c.tokenURL = b + "/2/oauth2/token"
	}
	return c
}

func envOr(name, def string) string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv(name)), "/"); v != "" {
		return v
	}
	return def
}

func mode(a contract.Account) string {
	if strings.EqualFold(strings.TrimSpace(a.Meta["mode"]), modeAPI) {
		return modeAPI
	}
	return modeCompose
}

func handleOf(a contract.Account) string {
	return strings.TrimPrefix(strings.TrimSpace(a.Handle), "@")
}

func postText(v contract.Variant) string {
	body := strings.TrimSpace(v.Body)
	link := strings.TrimSpace(v.Link)
	if link == "" || strings.Contains(body, link) {
		return body
	}
	if body == "" {
		return link
	}
	return body + " " + link
}

func clientOf(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{Timeout: 2 * time.Minute}
}
