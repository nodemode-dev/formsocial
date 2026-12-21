package providers

import (
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/formsecrets"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const Route = "/api/providers"

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "providers" }

func plain(err error) error {
	var f *httpx.Failure
	var k *formsecrets.Error
	var p *ProviderError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &f):
		return err
	case errors.As(err, &k):
		return httpx.Fail(http.StatusInternalServerError, "keys", "The key store could not be used: "+err.Error())
	case errors.As(err, &p):
		return httpx.Fail(http.StatusBadGateway, "provider", p.Message)
	}
	return httpx.Fail(http.StatusBadRequest, "bad_provider", err.Error())
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	auth := d.Services.Auth
	state := func(w http.ResponseWriter, req *http.Request) error {
		p, a, err := s.Current(req.Context())
		if err != nil {
			return err
		}
		has, ends, err := s.HasKey(req.Context(), p)
		if who := contract.PrincipalFrom(req.Context()); who == nil || who.Role != "owner" {
			ends = nil
		}
		out := map[string]any{"providers": p, "assistant": a, "presets": Presets, "has_key": has, "key_last4": ends, "error": ""}
		if err != nil {
			out["error"] = err.Error()
		}
		if kept, ok := d.Services.Secrets.(interface{ Where() map[string]string }); ok {
			out["keys"] = kept.Where()
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}
	r.Handle("GET "+Route, auth.Require(httpx.Wrap(d.Log, state)))
	r.Handle("PUT "+Route, auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			Providers Setting   `json:"providers"`
			Assistant Assistant `json:"assistant"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if err := plain(s.Save(req.Context(), in.Providers, in.Assistant)); err != nil {
			return err
		}
		return state(w, req)
	})))
	r.Handle("PUT "+Route+"/{id}/key", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			Key string `json:"key"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if err := plain(s.SetKey(req.Context(), req.PathValue("id"), in.Key)); err != nil {
			return err
		}
		return state(w, req)
	})))
	r.Handle("GET "+Route+"/{id}/models", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		models, err := s.Models(req.Context(), req.PathValue("id"))
		if err != nil {
			return plain(err)
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"models": models})
		return nil
	})))
	return nil
}
