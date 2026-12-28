package links

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "links" }

func (m module) Stop() { m.s.Stop() }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	r.Handle("GET "+contract.RoutePublicMedia+"/{token}", http.HandlerFunc(s.serve))
	r.Handle("GET "+contract.RoutePublicMedia+"/{token}/{name}", http.HandlerFunc(s.serve))
	r.Handle("GET "+contract.RoutePublish+"/links/status", d.Services.Auth.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		httpx.JSON(w, http.StatusOK, s.status())
		return nil
	})))
	s.start()
	return nil
}

type status struct {
	Available bool   `json:"available"`
	PublicURL string `json:"public_url"`
	Message   string `json:"message"`
}

func (s *Service) status() status {
	if s.Available() {
		return status{Available: true, PublicURL: s.d.Config.PublicURL, Message: "FormSocial has a public address, " + s.d.Config.PublicURL + ". Instagram and Threads fetch the video or picture from it for a few minutes while a post is made. The link works only for that one file and stops working soon after."}
	}
	msg := "FormSocial has no public https address. Instagram and Threads do not take an uploaded file: they fetch it from a web address, so they cannot be posted to until one is set. Put this server behind an https address, set FORMSOCIAL_PUBLIC_URL to it and restart. Other platforms work without it."
	if s.d.Config.PublicURL != "" {
		msg = "The public address " + s.d.Config.PublicURL + " does not start with https, and the platforms only fetch from https addresses. Change FORMSOCIAL_PUBLIC_URL to the https address and restart."
	}
	return status{Available: false, PublicURL: s.d.Config.PublicURL, Message: msg}
}

func gone(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	http.Error(w, "This link does not exist or has run out.", http.StatusNotFound)
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if len(token) < 40 || len(token) > 64 {
		gone(w)
		return
	}
	ctx := r.Context()
	hash := digest(token)
	var assetID string
	var expires int64
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT asset_id, expires_at FROM media_links WHERE hash = ?`, hash).Scan(&assetID, &expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires < store.Now()) {
		gone(w)
		return
	}
	if err != nil {
		s.d.Log.Error("media link lookup failed", "err", err)
		http.Error(w, "Something went wrong on the server.", http.StatusInternalServerError)
		return
	}
	media := s.d.Services.Media
	if media == nil {
		gone(w)
		return
	}
	a, err := media.Get(ctx, assetID)
	if err != nil {
		gone(w)
		return
	}
	p, err := media.Path(ctx, assetID)
	if err != nil {
		gone(w)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		gone(w)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		gone(w)
		return
	}
	_, _ = s.d.Store.Write.ExecContext(context.WithoutCancel(ctx), `UPDATE media_links SET hits = hits + 1 WHERE hash = ?`, hash)
	h := w.Header()
	if a.Mime != "" {
		h.Set("Content-Type", a.Mime)
	}
	if d := mime.FormatMediaType("inline", map[string]string{"filename": a.Name}); d != "" {
		h.Set("Content-Disposition", d)
	}
	h.Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; img-src 'self'; style-src 'unsafe-inline'; sandbox allow-same-origin")
	h.Set("Cache-Control", "private, max-age=60")
	h.Set("X-Robots-Tag", "noindex")
	http.ServeContent(w, r, "", time.UnixMilli(a.CreatedAt), f)
}
