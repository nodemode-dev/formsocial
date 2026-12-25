package publish

import (
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "publish" }

func options(w http.ResponseWriter, r *http.Request) (contract.PublishOptions, error) {
	var opt contract.PublishOptions
	if r.ContentLength == 0 {
		return opt, nil
	}
	err := httpx.Decode(w, r, &opt)
	var f *httpx.Failure
	if errors.As(err, &f) && f.Code == "empty_body" {
		return opt, nil
	}
	return opt, err
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	need := d.Services.Auth.Require
	owner := d.Services.Auth.RequireOwner
	base := contract.RoutePublish
	wrap := func(f httpx.Func) http.Handler { return httpx.Wrap(d.Log, f) }
	d.Services.Jobs.Register(JobKind, jobParallel, s.handle)
	if q, ok := d.Services.Jobs.(interface {
		OnDrop(string, func(contract.Job))
	}); ok {
		q.OnDrop(JobKind, s.dropped)
	}

	r.Handle("GET "+base+"/connectors", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		httpx.JSON(w, http.StatusOK, map[string]any{"connectors": s.Connectors()})
		return nil
	})))
	r.Handle("POST "+base+"/variants/{id}", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		opt, err := options(w, req)
		if err != nil {
			return err
		}
		j, err := s.PublishVariant(req.Context(), req.PathValue("id"), opt)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})))
	r.Handle("POST "+base+"/posts/{id}", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		opt, err := options(w, req)
		if err != nil {
			return err
		}
		jobs, skipped, err := s.publishPost(req.Context(), req.PathValue("id"), opt)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, map[string]any{"jobs": jobs, "skipped": skipped})
		return nil
	})))
	r.Handle("GET "+base+"/posts/{id}", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.Publications(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"publications": list})
		return nil
	})))
	r.Handle("GET "+base+"/posts/{id}/plan", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		p, err := s.Plan(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	})))
	r.Handle("GET "+base+"/publications/{id}", need(wrap(func(w http.ResponseWriter, req *http.Request) error {
		p, err := s.Publication(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	})))
	r.Handle("GET "+base+"/publications", need(wrap(s.recentRoute)))
	r.Handle("POST "+base+"/publications/{id}/posted", need(wrap(s.postedRoute)))
	r.Handle("POST "+base+"/publications/{id}/check", need(wrap(s.resumeRoute)))
	r.Handle("POST "+base+"/accounts/{id}/check", owner(wrap(func(w http.ResponseWriter, req *http.Request) error {
		c, err := s.check(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, c)
		return nil
	})))
	r.Handle("POST "+contract.RouteOAuth+"/{accountId}/start", owner(wrap(s.oauthStart)))
	r.Handle("GET "+contract.RouteOAuth+"/callback", d.Services.Auth.Optional(http.HandlerFunc(s.oauthCallback)))
	r.Handle("POST "+contract.RouteOAuth+"/{accountId}/finish", owner(wrap(s.oauthFinish)))
	return nil
}
