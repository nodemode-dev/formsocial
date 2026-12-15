package publish

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type signIn struct {
	state string
	query url.Values
}

type signIns struct {
	mu      sync.Mutex
	waiting map[string]signIn
}

func (s *signIns) put(accountID string, v signIn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting == nil {
		s.waiting = map[string]signIn{}
	}
	s.waiting[accountID] = v
}

func (s *signIns) take(accountID string) (signIn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.waiting[accountID]
	delete(s.waiting, accountID)
	return v, ok
}

func (s *Service) handoff(w http.ResponseWriter, r *http.Request, state string) {
	var accountID string
	var expires int64
	err := s.d.Store.Read.QueryRowContext(r.Context(), `SELECT account_id, expires_at FROM oauth_states WHERE state = ?`, state).Scan(&accountID, &expires)
	if errors.Is(err, sql.ErrNoRows) || state == "" || (err == nil && expires < store.Now()) {
		page(w, http.StatusBadRequest, false, "This sign-in has run out or was already used. Go back to FormSocial and press Connect again.")
		return
	}
	if err != nil {
		s.d.Log.Error("oauth state lookup failed", "err", err)
		page(w, http.StatusInternalServerError, false, "Something went wrong on the server. Go back to FormSocial and press Connect again.")
		return
	}
	s.signs.put(accountID, signIn{state: state, query: r.URL.Query()})
	page(w, http.StatusOK, true, "Go back to FormSocial to finish. It completes the sign-in there, as the person who pressed Connect.")
}

func (s *Service) oauthFinish(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := contract.PrincipalFrom(ctx)
	if p == nil || p.Via != "session" {
		return httpx.Fail(http.StatusForbidden, "session_only", "Finish the sign-in from the FormSocial window while you are signed in.")
	}
	got, ok := s.signs.take(r.PathValue("accountId"))
	if !ok {
		httpx.JSON(w, http.StatusOK, map[string]any{"finished": false})
		return nil
	}
	var row oauthRow
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT account_id, verifier, redirect_uri, created_by, expires_at FROM oauth_states WHERE state = ?`, got.state).
		Scan(&row.accountID, &row.verifier, &row.redirect, &row.by, &row.expires)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.Fail(http.StatusBadRequest, "expired", "This sign-in has run out or was already used. Press Connect again.")
	}
	if err != nil {
		return err
	}
	if row.accountID != r.PathValue("accountId") || (row.by != "" && row.by != p.UserID) {
		return httpx.Fail(http.StatusForbidden, "not_yours", "Someone else started this sign-in. The person who pressed Connect must finish it.")
	}
	res, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM oauth_states WHERE state = ?`, got.state)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return httpx.Fail(http.StatusBadRequest, "used", "This sign-in was already used. Press Connect again.")
	}
	if row.expires < store.Now() {
		return httpx.Fail(http.StatusBadRequest, "expired", fmt.Sprintf("This sign-in took longer than %d minutes and ran out. Press Connect again.", int(stateLife.Minutes())))
	}
	done, msg := s.finishOAuth(ctx, row, got.query)
	httpx.JSON(w, http.StatusOK, map[string]any{"finished": true, "ok": done, "message": msg})
	return nil
}
