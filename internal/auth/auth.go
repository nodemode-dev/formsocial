package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	cookieName  = "formsocial_session"
	sessionLife = 30 * 24 * time.Hour
	tabLife     = 12 * time.Hour
	apiPrefix   = "fsl_"
	tabPrefix   = "fsl_tab_"
	iterations  = 310000
	minPassword = 10
)

type Service struct {
	st   *store.Store
	desk desktop
}

func New(st *store.Store) *Service { return &Service{st: st} }

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func digest(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func checkPassword(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	var rounds int
	if _, err := fmt.Sscanf(parts[1], "%d", &rounds); err != nil || rounds < 1 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func (s *Service) userCount(ctx context.Context) (int, error) {
	var n int
	err := s.st.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Service) createUser(ctx context.Context, name, display, password, role string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "", httpx.Fail(http.StatusBadRequest, "name_needed", "give a user name")
	}
	if len(password) < minPassword {
		return "", httpx.Fail(http.StatusBadRequest, "password_short", fmt.Sprintf("the password needs at least %d characters", minPassword))
	}
	hash, err := hashPassword(password)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	_, err = s.st.Write.ExecContext(ctx, `INSERT INTO users (id, name, display, role, password_hash, created_at) VALUES (?, ?, ?, ?, ?, ?)`, id, name, strings.TrimSpace(display), role, hash, store.Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return "", httpx.Fail(http.StatusConflict, "name_taken", "that user name is already in use")
		}
		return "", err
	}
	return id, nil
}

func (s *Service) principal(ctx context.Context, userID, via string) (*contract.Principal, error) {
	p := &contract.Principal{UserID: userID, Via: via}
	err := s.st.Read.QueryRowContext(ctx, `SELECT name, role FROM users WHERE id = ?`, userID).Scan(&p.Name, &p.Role)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) Resolve(ctx context.Context, bearer string) (*contract.Principal, error) {
	if !strings.HasPrefix(bearer, apiPrefix) {
		return nil, httpx.Fail(http.StatusUnauthorized, "bad_token", "that token is not a FormSocial token")
	}
	var userID, kind string
	var expires int64
	hash := digest(bearer)
	err := s.st.Read.QueryRowContext(ctx, `SELECT user_id, kind, expires_at FROM tokens WHERE hash = ?`, hash).Scan(&userID, &kind, &expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires > 0 && expires < store.Now()) {
		return nil, httpx.Fail(http.StatusUnauthorized, "bad_token", "that token is unknown or has run out")
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.st.Write.ExecContext(ctx, `UPDATE tokens SET last_used_at = ? WHERE hash = ?`, store.Now(), hash)
	return s.principal(ctx, userID, kind)
}

func (s *Service) fromRequest(r *http.Request) (*contract.Principal, error) {
	ctx := r.Context()
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return s.Resolve(ctx, strings.TrimSpace(strings.TrimPrefix(h, "Bearer ")))
	}
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, httpx.Fail(http.StatusUnauthorized, "signed_out", "sign in first")
	}
	var userID string
	var expires int64
	err = s.st.Read.QueryRowContext(ctx, `SELECT user_id, expires_at FROM sessions WHERE hash = ?`, digest(c.Value)).Scan(&userID, &expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires < store.Now()) {
		return nil, httpx.Fail(http.StatusUnauthorized, "signed_out", "sign in first")
	}
	if err != nil {
		return nil, err
	}
	return s.principal(ctx, userID, "session")
}

func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return strings.HasSuffix(origin, "://"+r.Host)
}

func (s *Service) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := s.fromRequest(r)
		if err != nil {
			httpx.Problem(w, nil, err)
			return
		}
		if p.Via == "session" && !sameOrigin(r) {
			httpx.Error(w, http.StatusForbidden, "cross_origin", "this request came from another site")
			return
		}
		next.ServeHTTP(w, r.WithContext(contract.WithPrincipal(r.Context(), p)))
	})
}

func (s *Service) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, err := s.fromRequest(r); err == nil && p != nil {
			r = r.WithContext(contract.WithPrincipal(r.Context(), p))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) RequireOwner(next http.Handler) http.Handler {
	return s.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := contract.PrincipalFrom(r.Context()); p == nil || p.Role != "owner" {
			httpx.Error(w, http.StatusForbidden, "owner_only", "only an owner can do this")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func (s *Service) issueToken(ctx context.Context, userID, kind, label string, life time.Duration) (string, error) {
	prefix := apiPrefix
	if kind == "tab" {
		prefix = tabPrefix
	}
	token := prefix + random(32)
	var expires int64
	if life > 0 {
		expires = time.Now().Add(life).UnixMilli()
	}
	_, err := s.st.Write.ExecContext(ctx, `INSERT INTO tokens (hash, user_id, kind, label, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`, digest(token), userID, kind, label, store.Now(), expires)
	return token, err
}

func (s *Service) IssueTabToken(ctx context.Context, userID, label string) (string, func(), error) {
	token, err := s.issueToken(ctx, userID, "tab", label, tabLife)
	if err != nil {
		return "", nil, err
	}
	revoke := func() {
		_, _ = s.st.Write.ExecContext(context.Background(), `DELETE FROM tokens WHERE hash = ?`, digest(token))
	}
	return token, revoke, nil
}

func (s *Service) startSession(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) error {
	value := random(32)
	expires := time.Now().Add(sessionLife)
	if _, err := s.st.Write.ExecContext(ctx, `INSERT INTO sessions (hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`, digest(value), userID, store.Now(), expires.UnixMilli()); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", Expires: expires, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	return nil
}

type credentials struct {
	Name     string `json:"name"`
	Display  string `json:"display"`
	Password string `json:"password"`
}

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "auth" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	base := contract.RouteAuth
	r.Handle("GET /desktop/enter", httpx.Wrap(d.Log, s.desktopEnter))
	r.Handle("GET "+base+"/state", httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		n, err := s.userCount(req.Context())
		if err != nil {
			return err
		}
		out := map[string]any{"needs_setup": n == 0 && !s.Desktop(), "user": nil, "desktop": s.Desktop()}
		if p, err := s.fromRequest(req); err == nil {
			out["user"] = p
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}))
	r.Handle("POST "+base+"/setup", httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		n, err := s.userCount(req.Context())
		if err != nil {
			return err
		}
		if n > 0 {
			return httpx.Fail(http.StatusConflict, "already_set_up", "an owner already exists; sign in instead")
		}
		var in credentials
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		id, err := s.createUser(req.Context(), in.Name, in.Display, in.Password, "owner")
		if err != nil {
			return err
		}
		if err := s.startSession(req.Context(), w, req, id); err != nil {
			return err
		}
		p, err := s.principal(req.Context(), id, "session")
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"user": p})
		return nil
	}))
	r.Handle("POST "+base+"/login", httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in credentials
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		var id, hash string
		err := s.st.Read.QueryRowContext(req.Context(), `SELECT id, password_hash FROM users WHERE name = ?`, strings.ToLower(strings.TrimSpace(in.Name))).Scan(&id, &hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || !checkPassword(hash, in.Password) {
			return httpx.Fail(http.StatusUnauthorized, "wrong_login", "the name or the password is wrong")
		}
		if err := s.startSession(req.Context(), w, req, id); err != nil {
			return err
		}
		p, err := s.principal(req.Context(), id, "session")
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"user": p})
		return nil
	}))
	r.Handle("POST "+base+"/logout", httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if c, err := req.Cookie(cookieName); err == nil {
			_, _ = s.st.Write.ExecContext(req.Context(), `DELETE FROM sessions WHERE hash = ?`, digest(c.Value))
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	}))
	r.Handle("GET "+base+"/users", s.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		rows, err := s.st.Read.QueryContext(req.Context(), `SELECT id, name, display, role FROM users ORDER BY created_at`)
		if err != nil {
			return err
		}
		defer rows.Close()
		list := []map[string]string{}
		for rows.Next() {
			var id, name, display, role string
			if err := rows.Scan(&id, &name, &display, &role); err != nil {
				return err
			}
			list = append(list, map[string]string{"id": id, "name": name, "display": display, "role": role})
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"users": list})
		return rows.Err()
	})))
	r.Handle("GET "+base+"/users/{id}", s.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var id, name, display, role string
		err := s.st.Read.QueryRowContext(req.Context(), `SELECT id, name, display, role FROM users WHERE id = ?`, req.PathValue("id")).Scan(&id, &name, &display, &role)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.Fail(http.StatusNotFound, "not_found", "That person is not in FormSocial. They may have been removed.")
		}
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"id": id, "name": name, "display": display, "role": role})
		return nil
	})))
	r.Handle("POST "+base+"/users", s.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in credentials
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		id, err := s.createUser(req.Context(), in.Name, in.Display, in.Password, "member")
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
		return nil
	})))
	r.Handle("POST "+base+"/tokens", s.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			Label string `json:"label"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		p := contract.PrincipalFrom(req.Context())
		if p.Via != "session" {
			return httpx.Fail(http.StatusForbidden, "session_only", "make tokens while signed in, not with another token")
		}
		token, err := s.issueToken(req.Context(), p.UserID, "api", strings.TrimSpace(in.Label), 0)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"token": token, "note": "shown once; store it now"})
		return nil
	})))
	return nil
}
