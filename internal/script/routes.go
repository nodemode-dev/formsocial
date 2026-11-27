package script

import (
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "script" }

type statusBody struct {
	Status string `json:"status"`
}

type takeBody struct {
	TakeID string `json:"take_id"`
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	base := contract.RouteScripts
	need := d.Services.Auth.Require
	handle := func(pattern string, f httpx.Func) {
		r.Handle(pattern, need(httpx.Wrap(d.Log, f)))
	}
	handle("GET "+base, func(w http.ResponseWriter, req *http.Request) error {
		var list []contract.Script
		var err error
		if postID := req.URL.Query().Get("post_id"); postID != "" {
			list, err = m.s.ForPost(req.Context(), postID)
		} else {
			list, err = m.s.List(req.Context())
		}
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"scripts": list})
		return nil
	})
	handle("POST "+base, func(w http.ResponseWriter, req *http.Request) error {
		var in contract.Script
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		in.ID = ""
		out, err := m.s.Save(req.Context(), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, out)
		return nil
	})
	handle("GET "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		out, err := m.s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	handle("PUT "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		var in contract.Script
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		in.ID = req.PathValue("id")
		out, err := m.s.Save(req.Context(), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	handle("DELETE "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		if err := m.s.Delete(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	handle("PUT "+base+"/{id}/status", func(w http.ResponseWriter, req *http.Request) error {
		var in statusBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if err := m.s.SetStatus(req.Context(), req.PathValue("id"), in.Status); err != nil {
			return err
		}
		out, err := m.s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	handle("POST "+base+"/{id}/beats", func(w http.ResponseWriter, req *http.Request) error {
		var in contract.Beat
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		in.ID = ""
		in.ScriptID = req.PathValue("id")
		out, err := m.s.SaveBeat(req.Context(), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, out)
		return nil
	})
	handle("PUT "+base+"/{id}/beats/{beat}", func(w http.ResponseWriter, req *http.Request) error {
		var in contract.Beat
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		in.ID = req.PathValue("beat")
		in.ScriptID = req.PathValue("id")
		out, err := m.s.SaveBeat(req.Context(), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	handle("PUT "+base+"/{id}/beats/{beat}/take", func(w http.ResponseWriter, req *http.Request) error {
		var in takeBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		b, err := m.s.Beat(req.Context(), req.PathValue("beat"))
		if err != nil {
			return err
		}
		if b.ScriptID != req.PathValue("id") {
			return httpx.Fail(http.StatusNotFound, "not_found", "that beat is not in this script")
		}
		if err := m.s.SetBeatTake(req.Context(), b.ID, in.TakeID); err != nil {
			return err
		}
		out, err := m.s.Beat(req.Context(), b.ID)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	return nil
}
