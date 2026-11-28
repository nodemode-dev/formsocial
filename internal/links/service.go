package links

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	defaultTTL = 15 * 60
	maxTTL     = 24 * 60 * 60
	sweepEvery = time.Hour
)

type Service struct {
	d    *app.Deps
	once sync.Once
	stop chan struct{}
}

var _ contract.Links = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d, stop: make(chan struct{})}, nil
}

func (s *Service) Available() bool {
	return strings.HasPrefix(strings.ToLower(s.d.Config.PublicURL), "https://")
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Create(ctx context.Context, assetID string, ttlSeconds int) (string, error) {
	if !s.Available() {
		return "", httpx.Fail(http.StatusConflict, "no_public_url", "FormSocial has no public https address, so a platform cannot fetch the file. Set FORMSOCIAL_PUBLIC_URL to the https address of this server, restart it, then try again.")
	}
	media := s.d.Services.Media
	if media == nil {
		return "", httpx.Fail(http.StatusServiceUnavailable, "media_missing", "the media library is not running")
	}
	a, err := media.Get(ctx, assetID)
	if err != nil {
		return "", err
	}
	if ttlSeconds <= 0 {
		ttlSeconds = defaultTTL
	}
	if ttlSeconds > maxTTL {
		ttlSeconds = maxTTL
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := store.Now()
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO media_links (hash, asset_id, created_at, expires_at) VALUES (?, ?, ?, ?)`, digest(token), a.ID, now, now+int64(ttlSeconds)*1000); err != nil {
		return "", err
	}
	return strings.TrimRight(s.d.Config.PublicURL, "/") + contract.RoutePublicMedia + "/" + token + "/" + safeName(a), nil
}

func safeName(a contract.Asset) string {
	name := strings.ToLower(path.Base(strings.ReplaceAll(a.Name, "\\", "/")))
	var b strings.Builder
	dash := false
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_'
		if ok {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(strings.ReplaceAll(b.String(), "-.", "."), "-.")
	if out == "" {
		out = "file"
	}
	if path.Ext(out) == "" {
		out += extFor(a)
	}
	if len(out) > 120 {
		out = out[len(out)-120:]
	}
	return out
}

func extFor(a contract.Asset) string {
	switch {
	case strings.HasPrefix(a.Mime, "video/mp4"):
		return ".mp4"
	case strings.HasPrefix(a.Mime, "image/png"):
		return ".png"
	case strings.HasPrefix(a.Mime, "image/jpeg"):
		return ".jpg"
	case strings.HasPrefix(a.Mime, "image/webp"):
		return ".webp"
	}
	return ""
}

func (s *Service) Sweep(ctx context.Context) (int64, error) {
	res, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM media_links WHERE expires_at < ?`, store.Now())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Service) start() {
	go func() {
		t := time.NewTicker(sweepEvery)
		defer t.Stop()
		for {
			if n, err := s.Sweep(context.Background()); err != nil {
				s.d.Log.Warn("could not remove expired media links", "err", err)
			} else if n > 0 {
				s.d.Log.Info("removed expired media links", "count", n)
			}
			select {
			case <-s.stop:
				return
			case <-t.C:
			}
		}
	}()
}

func (s *Service) Stop() {
	s.once.Do(func() {
		close(s.stop)
	})
}
