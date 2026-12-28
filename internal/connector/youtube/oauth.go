package youtube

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
)

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

func (connector) AuthURL(credential map[string]string, redirectURI, state, verifier string) (string, error) {
	clientID := strings.TrimSpace(credential[fieldClientID])
	if clientID == "" {
		return "", errors.New("YouTube needs the OAuth client ID first. Paste the client ID and secret from Google Cloud, save, then connect again.")
	}
	if strings.TrimSpace(credential[fieldSecret]) == "" {
		return "", errors.New("YouTube needs the OAuth client secret first. Paste it from Google Cloud, save, then connect again.")
	}
	if redirectURI == "" || state == "" || verifier == "" {
		return "", errors.New("FormSocial could not start the YouTube sign-in. Try Connect again.")
	}
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", scopeUpload+" "+scopeReadonly)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("include_granted_scopes", "true")
	q.Set("state", state)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	q.Set("code_challenge_method", "S256")
	return authBase() + pathAuthorize + "?" + q.Encode(), nil
}

func (connector) Exchange(ctx context.Context, credential map[string]string, redirectURI, code, verifier string, client *http.Client) (map[string]string, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("Google did not send a sign-in code back. Press Connect and finish the Google sign-in again.")
	}
	form := url.Values{}
	form.Set("client_id", strings.TrimSpace(credential[fieldClientID]))
	form.Set("client_secret", strings.TrimSpace(credential[fieldSecret]))
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	reply, err := postToken(ctx, httpClient(client), form)
	if errors.Is(err, errGrant) {
		return nil, errors.New("Google refused the sign-in code. It may have expired or been used already. Press Connect and sign in with Google again.")
	}
	if err != nil {
		return nil, err
	}
	out := copyCred(credential)
	if reply.RefreshToken != "" {
		out[fieldRefresh] = reply.RefreshToken
	}
	if out[fieldRefresh] == "" {
		return nil, errors.New("Google signed you in but sent no refresh token, so FormSocial could not keep the YouTube account connected. Remove FormSocial from your Google account's third-party access, then connect again.")
	}
	applyAccess(out, reply)
	return out, nil
}

type tokens struct {
	cred    map[string]string
	client  *http.Client
	changed bool
}

func newTokens(credential map[string]string, client *http.Client) *tokens {
	return &tokens{cred: copyCred(credential), client: httpClient(client)}
}

func (t *tokens) access(ctx context.Context) (string, error) {
	if t.cred[fieldAccess] != "" && !t.nearExpiry() {
		return t.cred[fieldAccess], nil
	}
	if err := t.refresh(ctx); err != nil {
		return "", err
	}
	return t.cred[fieldAccess], nil
}

func (t *tokens) nearExpiry() bool {
	at, err := strconv.ParseInt(strings.TrimSpace(t.cred[fieldExpiresAt]), 10, 64)
	if err != nil || at == 0 {
		return true
	}
	return time.Now().Unix()+refreshMargin >= at
}

func (t *tokens) refresh(ctx context.Context) error {
	if strings.TrimSpace(t.cred[fieldClientID]) == "" || strings.TrimSpace(t.cred[fieldSecret]) == "" {
		return errors.New("YouTube needs the OAuth client ID and secret. Paste them from Google Cloud, save, then connect the account.")
	}
	if strings.TrimSpace(t.cred[fieldRefresh]) == "" {
		return errors.New("The YouTube account is not connected yet. Press Connect and sign in with Google.")
	}
	form := url.Values{}
	form.Set("client_id", strings.TrimSpace(t.cred[fieldClientID]))
	form.Set("client_secret", strings.TrimSpace(t.cred[fieldSecret]))
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", strings.TrimSpace(t.cred[fieldRefresh]))
	reply, err := postToken(ctx, t.client, form)
	if err != nil {
		return err
	}
	if reply.RefreshToken != "" {
		t.cred[fieldRefresh] = reply.RefreshToken
	}
	applyAccess(t.cred, reply)
	t.changed = true
	return nil
}

func (t *tokens) updated() map[string]string {
	if !t.changed {
		return nil
	}
	return copyCred(t.cred)
}

func postToken(ctx context.Context, client *http.Client, form url.Values) (tokenReply, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenBase()+pathToken, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenReply{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return tokenReply{}, fmt.Errorf("FormSocial could not reach Google to renew the YouTube sign-in. Check the internet connection and try again. (%s)", plainNetErr(err))
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyLen))
	var reply tokenReply
	_ = json.Unmarshal(raw, &reply)
	if resp.StatusCode == http.StatusOK && reply.AccessToken != "" {
		return reply, nil
	}
	return tokenReply{}, tokenError(resp.StatusCode, reply.Error)
}

type authError string

func (e authError) Error() string { return string(e) }

func (authError) AuthFailure() bool { return true }

var errGrant error = authError("Google no longer accepts the saved YouTube sign-in: the refresh token expired or was revoked. " +
	"This usually means the OAuth consent screen in Google Cloud is still in Testing, where refresh tokens stop working after 7 days. " +
	"Set the consent screen to In production (or Internal for a Workspace account), then press Connect and sign in again.")

func tokenError(status int, code string) error {
	switch code {
	case "invalid_grant":
		return errGrant
	case "invalid_client", "unauthorized_client":
		return errors.New("Google did not accept the YouTube OAuth client ID or secret. Copy both again from Google Cloud, save them, then connect again.")
	case "redirect_uri_mismatch":
		return errors.New("Google refused the redirect address. In Google Cloud, add <server>/api/oauth/callback to the OAuth client's authorized redirect addresses, then connect again.")
	}
	return fmt.Errorf("Google refused to renew the YouTube sign-in (status %d). Press Connect and sign in again.", status)
}

func applyAccess(cred map[string]string, reply tokenReply) {
	cred[fieldAccess] = reply.AccessToken
	expires := reply.ExpiresIn
	if expires <= 0 {
		expires = 3600
	}
	cred[fieldExpiresAt] = strconv.FormatInt(time.Now().Unix()+expires, 10)
}

func copyCred(in map[string]string) map[string]string {
	out := make(map[string]string, len(in)+3)
	for k, v := range in {
		out[k] = v
	}
	return out
}
