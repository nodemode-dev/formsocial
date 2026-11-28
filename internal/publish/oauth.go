package publish

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const stateLife = 10 * time.Minute

func randomText(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func callbackURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + contract.RouteOAuth + "/callback"
}

func (s *Service) oauthStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	_, accounts, err := s.services()
	if err != nil {
		return err
	}
	a, err := accounts.Get(ctx, r.PathValue("accountId"))
	if err != nil {
		return err
	}
	name := s.platformName(a.Platform)
	c, ok := s.Connector(a.Platform)
	if !ok {
		return httpx.Fail(http.StatusConflict, "no_connector", fmt.Sprintf("FormSocial cannot post to %s yet.", name))
	}
	oc, ok := c.(contract.OAuthConnector)
	if !ok {
		return httpx.Fail(http.StatusConflict, "no_oauth", fmt.Sprintf("%s does not use a sign-in page here. Paste the details under Accounts instead.", name))
	}
	cred, err := s.credential(ctx, c.Info(), a)
	if err != nil {
		cred = map[string]string{}
	}
	state, verifier := randomText(32), randomText(48)
	redirect := callbackURL(r)
	link, err := oc.AuthURL(cred, redirect, state, verifier)
	if err != nil {
		return httpx.Fail(http.StatusConflict, "oauth_not_ready", strings.TrimSpace(err.Error()))
	}
	now := store.Now()
	by := ""
	if p := contract.PrincipalFrom(ctx); p != nil {
		by = p.UserID
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM oauth_states WHERE expires_at < ?`, now); err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO oauth_states (state, account_id, verifier, redirect_uri, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		state, a.ID, verifier, redirect, by, now, now+stateLife.Milliseconds()); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"url": link, "redirect_uri": redirect})
	return nil
}

type oauthRow struct {
	accountID, verifier, redirect, by string
	expires                           int64
}

func (s *Service) oauthCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	state := q.Get("state")
	p := contract.PrincipalFrom(ctx)
	if p == nil || p.Via != "session" {
		page(w, http.StatusForbidden, false, "Open this page in the browser where you are signed in to FormSocial.")
		return
	}
	var row oauthRow
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT account_id, verifier, redirect_uri, created_by, expires_at FROM oauth_states WHERE state = ?`, state).
		Scan(&row.accountID, &row.verifier, &row.redirect, &row.by, &row.expires)
	if errors.Is(err, sql.ErrNoRows) || state == "" {
		page(w, http.StatusBadRequest, false, "This sign-in has run out or was already used. Go back to FormSocial and press Connect again.")
		return
	}
	if err != nil {
		s.d.Log.Error("oauth state lookup failed", "err", err)
		page(w, http.StatusInternalServerError, false, "Something went wrong on the server. Go back to FormSocial and press Connect again.")
		return
	}
	if row.by != "" && row.by != p.UserID {
		page(w, http.StatusForbidden, false, "Someone else started this sign-in. The person who pressed Connect must finish it in their own browser.")
		return
	}
	var n int64
	res, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM oauth_states WHERE state = ?`, state)
	if err == nil {
		n, _ = res.RowsAffected()
	}
	if n != 1 {
		page(w, http.StatusBadRequest, false, "This sign-in was already used. Go back to FormSocial and press Connect again.")
		return
	}
	if row.expires < store.Now() {
		page(w, http.StatusBadRequest, false, "This sign-in took longer than 10 minutes and ran out. Go back to FormSocial and press Connect again.")
		return
	}
	ok, msg := s.finishOAuth(ctx, row, q)
	status := http.StatusOK
	if !ok {
		status = http.StatusBadRequest
	}
	page(w, status, ok, msg)
}

func (s *Service) finishOAuth(ctx context.Context, row oauthRow, q map[string][]string) (bool, string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	_, accounts, err := s.services()
	if err != nil {
		return false, err.Error()
	}
	a, err := accounts.Get(ctx, row.accountID)
	if err != nil {
		return false, "The account was removed while you were signing in. Add it again under Accounts."
	}
	name := s.platformName(a.Platform)
	if e := get("error"); e != "" {
		why := get("error_description")
		if why == "" {
			why = e
		}
		return false, fmt.Sprintf("%s did not give access (%s). Go back to FormSocial and press Connect again if you want to try once more.", name, why)
	}
	code := get("code")
	if code == "" {
		return false, fmt.Sprintf("%s sent no sign-in code back. Go back to FormSocial and press Connect again.", name)
	}
	c, ok := s.Connector(a.Platform)
	oc, isOAuth := c.(contract.OAuthConnector)
	if !ok || !isOAuth {
		return false, fmt.Sprintf("FormSocial can no longer sign in to %s here.", name)
	}
	cred, err := s.credential(ctx, c.Info(), a)
	if err != nil {
		cred = map[string]string{}
	}
	tokens, err := oc.Exchange(ctx, cred, row.redirect, code, row.verifier, s.client())
	if err != nil {
		return false, fmt.Sprintf("%s did not finish the sign-in: %s Press Connect again.", name, strings.TrimSpace(err.Error()))
	}
	merged := maps.Clone(cred)
	if merged == nil {
		merged = map[string]string{}
	}
	for k, v := range tokens {
		if v != "" {
			merged[k] = v
		}
	}
	if err := accounts.SetCredential(ctx, a.ID, merged); err != nil {
		s.d.Log.Error("could not store oauth tokens", "account", a.ID, "err", err)
		return false, "The sign-in worked, but FormSocial could not save it. Press Connect again."
	}
	got, err := s.check(ctx, a.ID)
	if err != nil {
		return false, "The sign-in was saved, but checking the account failed: " + err.Error()
	}
	if !got.OK {
		return false, "The sign-in was saved, but the check failed: " + got.Message
	}
	return true, fmt.Sprintf("%s is connected. %s", name, got.Message)
}

func page(w http.ResponseWriter, status int, ok bool, message string) {
	title := "Sign-in did not work"
	if ok {
		title = "Signed in"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	h.Set("X-Robots-Tag", "noindex")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light dark"><title>FormSocial: %s</title>`+
		`<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:Canvas;color:CanvasText;font:16px/1.5 system-ui,sans-serif}main{max-width:32rem;padding:1.5rem 2rem;border:1px solid GrayText;border-radius:8px}h1{font-size:1.2rem;margin:0 0 .5rem}p{margin:.5rem 0}.small{color:GrayText}</style></head>`+
		`<body><main><h1>%s</h1><p>%s</p><p class="small">You can close this tab.</p></main></body></html>`,
		html.EscapeString(title), html.EscapeString(title), html.EscapeString(message))
}
