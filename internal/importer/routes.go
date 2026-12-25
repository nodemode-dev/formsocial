package importer

import (
	"context"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "importer" }

type pathBody struct {
	Path string `json:"path"`
}

func (m module) Stop() {
	if m.s.cancel != nil {
		m.s.cancel()
	}
}

type sourceBody struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	Auto *bool  `json:"auto"`
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	owner := d.Services.Auth.RequireOwner
	need := d.Services.Auth.Require
	watchCtx, cancel := context.WithCancel(context.Background())
	m.s.cancel = cancel
	go m.s.watch(watchCtx)
	base := contract.RouteImport + "/sources"
	r.Handle("GET "+base, need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		list, err := m.s.Sources(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"sources": list})
		return nil
	})))
	r.Handle("POST "+base, owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in sourceBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		src, err := m.s.Connect(req.Context(), in.Kind, in.Path, in.Auto == nil || *in.Auto)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, src)
		return nil
	})))
	r.Handle("POST "+base+"/{id}/sync", owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		src, err := m.s.Sync(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, src)
		return nil
	})))
	r.Handle("PATCH "+base+"/{id}", owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in sourceBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if in.Auto == nil {
			return httpx.Fail(http.StatusBadRequest, "nothing_to_change", "say whether to keep it in sync")
		}
		src, err := m.s.SetAuto(req.Context(), req.PathValue("id"), *in.Auto)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, src)
		return nil
	})))
	r.Handle("DELETE "+base+"/{id}", owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if err := m.s.Disconnect(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})))
	mixed := contract.RouteImport + "/mixed"
	r.Handle("GET "+mixed, owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		list, err := m.s.Mixed(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"mixed": list})
		return nil
	})))
	r.Handle("POST "+mixed+"/seen", owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if err := m.s.MixedSeen(req.Context()); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})))
	r.Handle("POST "+mixed+"/fix", owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			PostID  string `json:"post_id"`
			AssetID string `json:"asset_id"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if err := m.s.FixMixed(req.Context(), in.PostID, in.AssetID); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})))
	route := func(name string, run func(r *http.Request, path string) (contract.ImportReport, error)) {
		r.Handle("POST "+contract.RouteImport+"/"+name, owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
			var in pathBody
			if err := httpx.Decode(w, req, &in); err != nil {
				return err
			}
			m.s.mu.Lock()
			report, err := run(req, in.Path)
			m.s.mu.Unlock()
			if err != nil {
				return err
			}
			httpx.JSON(w, http.StatusOK, report)
			return nil
		})))
	}
	route("vo-scripts", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.VOScripts(req.Context(), path)
	})
	route("social-folder", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.SocialFolder(req.Context(), path)
	})
	route("post-kit", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.PostKit(req.Context(), path)
	})
	return nil
}
