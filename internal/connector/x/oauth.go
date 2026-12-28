package x

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type authError string

func (e authError) Error() string { return string(e) }

func (authError) AuthFailure() bool { return true }

var errReconnect error = authError("X did not accept the saved sign-in. Press Connect on the X account to sign in again, then try once more.")

func (c *Connector) AuthURL(credential map[string]string, redirectURI, state, verifier string) (string, error) {
	id := strings.TrimSpace(credential["client_id"])
	if id == "" {
		return "", errors.New("The X account has no Client ID. Copy the OAuth 2.0 Client ID from the X Developer Console into the account, then press Connect again.")
	}
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", id)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", scopes)
	q.Set("state", state)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	q.Set("code_challenge_method", "S256")
	return c.authorizeURL + "?" + strings.ReplaceAll(q.Encode(), "+", "%20"), nil
}

func (c *Connector) Exchange(ctx context.Context, credential map[string]string, redirectURI, code, verifier string, client *http.Client) (map[string]string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	tok, err := c.token(ctx, credential, form, clientOf(client))
	if err != nil {
		return nil, err
	}
	return mergeToken(credential, tok, c.now()), nil
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

func (c *Connector) token(ctx context.Context, credential map[string]string, form url.Values, client *http.Client) (tokenAnswer, error) {
	id := strings.TrimSpace(credential["client_id"])
	secret := strings.TrimSpace(credential["client_secret"])
	if id == "" {
		return tokenAnswer{}, errors.New("The X account has no Client ID. Add it to the account, then press Connect again.")
	}
	if secret == "" {
		form.Set("client_id", id)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if secret != "" {
		req.SetBasicAuth(id, secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("FormSocial could not reach X to sign in: %w. Check the server's internet connection and try again.", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok tokenAnswer
	_ = json.Unmarshal(raw, &tok)
	if resp.StatusCode != http.StatusOK || tok.AccessToken == "" {
		why := tok.Description
		if why == "" {
			why = tok.Error
		}
		if why == "" {
			why = "status " + strconv.Itoa(resp.StatusCode)
		}
		msg := fmt.Sprintf("X refused the sign-in (%s). Check the Client ID, Client secret and callback address in the X Developer Console, then press Connect again.", why)
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			return tokenAnswer{}, authError(msg)
		}
		return tokenAnswer{}, errors.New(msg)
	}
	return tok, nil
}

func mergeToken(credential map[string]string, tok tokenAnswer, now time.Time) map[string]string {
	out := make(map[string]string, len(credential)+3)
	for k, v := range credential {
		out[k] = v
	}
	out["access_token"] = tok.AccessToken
	if tok.RefreshToken != "" {
		out["refresh_token"] = tok.RefreshToken
	}
	if tok.ExpiresIn > 0 {
		out["expires_at"] = strconv.FormatInt(now.Add(time.Duration(tok.ExpiresIn)*time.Second).UnixMilli(), 10)
	} else {
		delete(out, "expires_at")
	}
	return out
}

type session struct {
	c       *Connector
	cred    map[string]string
	client  *http.Client
	changed bool
}

func (c *Connector) session(credential map[string]string, client *http.Client) *session {
	return &session{c: c, cred: credential, client: clientOf(client)}
}

func (s *session) updated() map[string]string {
	if !s.changed {
		return nil
	}
	return s.cred
}

func (s *session) refresh(ctx context.Context) error {
	rt := strings.TrimSpace(s.cred["refresh_token"])
	if rt == "" {
		return errReconnect
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", rt)
	tok, err := s.c.token(ctx, s.cred, form, s.client)
	var refused authError
	if errors.As(err, &refused) {
		return fmt.Errorf("%w %s", errReconnect, err.Error())
	}
	if err != nil {
		return err
	}
	s.cred = mergeToken(s.cred, tok, s.c.now())
	s.changed = true
	return nil
}

func (s *session) ready(ctx context.Context) error {
	if strings.TrimSpace(s.cred["access_token"]) == "" {
		if strings.TrimSpace(s.cred["refresh_token"]) != "" {
			return s.refresh(ctx)
		}
		return errors.New("The X account is not connected yet. Press Connect on the account and approve FormSocial on X.")
	}
	if ms, err := strconv.ParseInt(s.cred["expires_at"], 10, 64); err == nil && ms > 0 {
		if time.UnixMilli(ms).Sub(s.c.now()) < 5*time.Minute && s.cred["refresh_token"] != "" {
			return s.refresh(ctx)
		}
	}
	return nil
}

type bodyFunc func() (io.Reader, string, error)

func (s *session) do(ctx context.Context, method, endpoint string, body bodyFunc) (*http.Response, []byte, error) {
	if err := s.ready(ctx); err != nil {
		return nil, nil, err
	}
	for attempt := 0; ; attempt++ {
		var r io.Reader
		ctype := ""
		if body != nil {
			var err error
			if r, ctype, err = body(); err != nil {
				return nil, nil, err
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, r)
		if err != nil {
			return nil, nil, err
		}
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		req.Header.Set("Authorization", "Bearer "+s.cred["access_token"])
		req, sent := contract.Watch(req)
		resp, err := s.client.Do(req)
		if err != nil {
			failed := fmt.Errorf("FormSocial could not reach X: %w. Check the server's internet connection and try again.", err)
			if sent() {
				return nil, nil, contract.Unanswered(failed)
			}
			return nil, nil, failed
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			if attempt == 0 && s.cred["refresh_token"] != "" {
				if err := s.refresh(ctx); err != nil {
					return nil, nil, err
				}
				continue
			}
			return nil, nil, errReconnect
		}
		return resp, raw, nil
	}
}

func jsonBody(v any) bodyFunc {
	return func() (io.Reader, string, error) {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, "", err
		}
		return strings.NewReader(string(b)), "application/json", nil
	}
}
