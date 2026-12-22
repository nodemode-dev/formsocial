package account

import (
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "account" }

type platformOut struct {
	contract.PlatformSpec
	Fields     []Field `json:"fields"`
	Researched bool    `json:"researched"`
	Note       string  `json:"note"`
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	base := contract.RouteAccounts
	auth := d.Services.Auth

	r.Handle("GET "+base+"/platforms", auth.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		list := specs()
		out := make([]platformOut, 0, len(list))
		for _, p := range list {
			fields, ok := s.fieldsFor(p.ID)
			note := ""
			if !ok {
				note = "This build of FormSocial cannot post to " + p.Name + "."
			}
			out = append(out, platformOut{PlatformSpec: p, Fields: fields, Researched: ok, Note: note})
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"platforms": out})
		return nil
	})))

	r.Handle("GET "+base, auth.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.List(req.Context())
		if err != nil {
			return err
		}
		has := map[string]bool{}
		for _, a := range list {
			found, _, err := d.Services.Secrets.Known(req.Context(), secretName(a.ID))
			if err != nil {
				return err
			}
			has[a.ID] = found
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"accounts": list, "credential_set": has})
		return nil
	})))

	r.Handle("POST "+base, auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in createIn
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		a, err := s.create(req.Context(), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"account": a})
		return nil
	})))

	r.Handle("PATCH "+base+"/{id}", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in updateIn
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		a, err := s.update(req.Context(), req.PathValue("id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"account": a})
		return nil
	})))

	r.Handle("PUT "+base+"/{id}/credential", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in map[string]string
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		a, err := s.setCredential(req.Context(), req.PathValue("id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"account": a, "credential_set": true})
		return nil
	})))

	r.Handle("DELETE "+base+"/{id}", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if err := s.remove(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})))
	return nil
}
