package reddit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	defaultAPI  = "https://oauth.reddit.com"
	defaultAuth = "https://www.reddit.com"
	apiEnv      = "FORMSOCIAL_REDDIT_API_BASE"
	authEnv     = "FORMSOCIAL_REDDIT_AUTH_BASE"
	appVersion  = "v0.3.0"
)

type session struct {
	cred   map[string]string
	client *http.Client
	api    string
	auth   string
	fresh  bool
}

func base(env, def string) string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv(env)), "/"); v != "" {
		return v
	}
	return def
}

func username(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimPrefix(u, "/")
	u = strings.TrimPrefix(u, "u/")
	return u
}

func newSession(credential map[string]string, client *http.Client) (*session, error) {
	c := map[string]string{}
	for k, v := range credential {
		c[k] = v
	}
	c["username"] = username(c["username"])
	for _, k := range []string{"client_id", "client_secret", "username", "password"} {
		if strings.TrimSpace(c[k]) == "" {
			return nil, errors.New("The Reddit account is missing its " + strings.ReplaceAll(k, "_", " ") + ". Fill in all four fields from the Reddit app page and try again.")
		}
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &session{cred: c, client: client, api: base(apiEnv, defaultAPI), auth: base(authEnv, defaultAuth)}, nil
}

func (s *session) agent() string {
	return "server:formsocial:" + appVersion + " (by /u/" + s.cred["username"] + ")"
}

func (s *session) valid() bool {
	if s.cred["access_token"] == "" {
		return false
	}
	exp, err := strconv.ParseInt(s.cred["token_expires"], 10, 64)
	return err == nil && time.Now().Unix() < exp-60
}

func (s *session) ensure(ctx context.Context) error {
	if s.valid() {
		return nil
	}
	return s.login(ctx)
}

type tokenAnswer struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
	ExpiresIn   float64 `json:"expires_in"`
	Scope       string  `json:"scope"`
	Error       string  `json:"error"`
}

func (s *session) login(ctx context.Context) error {
	form := url.Values{"grant_type": {"password"}, "username": {s.cred["username"]}, "password": {s.cred["password"]}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.auth+"/api/v1/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(s.cred["client_id"], s.cred["client_secret"])
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", s.agent())
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("FormSocial could not reach Reddit to sign in. Check the internet connection and try again.")
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	var t tokenAnswer
	_ = json.Unmarshal(raw, &t)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New("Reddit refused the app id or secret. Copy both again from https://www.reddit.com/prefs/apps (the id is under the app name, the secret is labelled secret) and try again.")
	case resp.StatusCode == http.StatusTooManyRequests:
		return errors.New("Reddit says too many sign-ins were tried. Wait ten minutes and try again.")
	case t.Error == "invalid_grant":
		return errors.New("Reddit refused the username or password. Check both (the account must be listed as a developer of the app, and two-factor login may block this) and try again.")
	case t.Error != "":
		return errors.New("Reddit refused the sign-in (" + t.Error + "). Check that the app type is script and try again.")
	case resp.StatusCode/100 != 2 || t.AccessToken == "":
		return errors.New("Reddit did not give a sign-in token (status " + strconv.Itoa(resp.StatusCode) + "). Check the four account fields and try again.")
	}
	exp := int64(t.ExpiresIn)
	if exp <= 0 {
		exp = 3600
	}
	if exp < 1_000_000_000 {
		exp += time.Now().Unix()
	}
	s.cred["access_token"] = t.AccessToken
	s.cred["token_expires"] = strconv.FormatInt(exp, 10)
	s.fresh = true
	return nil
}

func (s *session) updated() map[string]string {
	if !s.fresh {
		return nil
	}
	return map[string]string{"access_token": s.cred["access_token"], "token_expires": s.cred["token_expires"]}
}

func (s *session) call(ctx context.Context, method, path string, form url.Values) (*http.Response, []byte, error) {
	if err := s.ensure(ctx); err != nil {
		return nil, nil, err
	}
	for attempt := 0; ; attempt++ {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, s.api+path, body)
		if err != nil {
			return nil, nil, err
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("Authorization", "bearer "+s.cred["access_token"])
		req.Header.Set("User-Agent", s.agent())
		req, sent := contract.Watch(req)
		resp, err := s.client.Do(req)
		if err != nil {
			failed := errors.New("FormSocial could not reach Reddit. Check the internet connection and try again.")
			if ctx.Err() != nil {
				failed = ctx.Err()
			}
			if sent() {
				return nil, nil, contract.Unanswered(failed)
			}
			return nil, nil, failed
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 && !s.fresh {
			if err := s.login(ctx); err != nil {
				return nil, nil, err
			}
			continue
		}
		return resp, raw, nil
	}
}
