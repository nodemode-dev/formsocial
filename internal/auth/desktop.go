package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"os/user"
	"strings"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func desktopName() string {
	if u, err := user.Current(); err == nil {
		var b strings.Builder
		for _, c := range strings.ToLower(u.Username) {
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
				b.WriteRune(c)
			}
		}
		if name := b.String(); name != "" && name != "root" {
			return name
		}
	}
	return "owner"
}

type desktop struct {
	mu      sync.Mutex
	key     string
	claimed bool
}

func (s *Service) SetDesktopKey(key string) { s.desk.key = key }

func (s *Service) Desktop() bool { return s.desk.key != "" }

func displayName() string {
	if u, err := user.Current(); err == nil {
		for _, n := range []string{u.Name, u.Username} {
			if n = strings.TrimSpace(strings.Split(n, ",")[0]); n != "" {
				return n
			}
		}
	}
	return "Owner"
}

func loopbackPeer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Service) desktopOwner(ctx context.Context) (string, error) {
	var id string
	err := s.st.Read.QueryRowContext(ctx, `SELECT id FROM users WHERE role = 'owner' ORDER BY created_at LIMIT 1`).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	n, err := s.userCount(ctx)
	if err != nil {
		return "", err
	}
	if n > 0 {
		return "", httpx.Fail(http.StatusConflict, "no_owner", "this data folder has users but no owner")
	}
	id = store.NewID()
	_, err = s.st.Write.ExecContext(ctx, `INSERT INTO users (id, name, display, role, password_hash, created_at) VALUES (?, ?, ?, 'owner', '', ?)`, id, desktopName(), displayName(), store.Now())
	return id, err
}

func (s *Service) desktopEnter(w http.ResponseWriter, r *http.Request) error {
	key := r.URL.Query().Get("key")
	if s.desk.key == "" || !loopbackPeer(r) || subtle.ConstantTimeCompare([]byte(key), []byte(s.desk.key)) != 1 {
		return httpx.Fail(http.StatusNotFound, "not_found", "not found")
	}
	ctx := r.Context()
	s.desk.mu.Lock()
	defer s.desk.mu.Unlock()
	id, err := s.desktopOwner(ctx)
	if err != nil {
		return err
	}
	if p, err := s.fromRequest(r); err != nil || p == nil || p.UserID != id {
		if s.desk.claimed {
			return httpx.Fail(http.StatusConflict, "already_claimed", "the FormSocial window has already signed in; quit FormSocial and open it again for a new window")
		}
		if err := s.startSession(ctx, w, r, id); err != nil {
			return err
		}
	}
	s.desk.claimed = true
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/#/home", http.StatusSeeOther)
	return nil
}
