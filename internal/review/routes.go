package review

import (
	"bytes"
	"net/http"
	"net/url"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "review" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	base := contract.RouteReview
	auth := d.Services.Auth
	h := func(f httpx.Func) http.Handler { return auth.Require(httpx.Wrap(d.Log, f)) }

	r.Handle("POST "+base+"/posts/{id}/request", h(func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			ReviewerID string `json:"reviewer_id"`
			Note       string `json:"note"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		rv, err := s.Request(req.Context(), req.PathValue("id"), in.ReviewerID, in.Note)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"review": rv})
		return nil
	}))

	r.Handle("POST "+base+"/{id}/decide", h(func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			State string `json:"state"`
			Note  string `json:"note"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		rv, err := s.Decide(req.Context(), req.PathValue("id"), in.State, in.Note)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"review": rv})
		return nil
	}))

	r.Handle("GET "+base+"/posts/{id}", h(func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.ForPost(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"reviews": list})
		return nil
	}))

	r.Handle("GET "+base+"/queue", h(func(w http.ResponseWriter, req *http.Request) error {
		who := ""
		if req.URL.Query().Get("all") == "" {
			if p := contract.PrincipalFrom(req.Context()); p != nil {
				who = p.UserID
			}
		}
		list, err := s.Queue(req.Context(), who)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"reviews": list})
		return nil
	}))

	r.Handle("POST "+base+"/posts/{id}/comments", h(func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			TargetKind string `json:"target_kind"`
			TargetID   string `json:"target_id"`
			ParentID   string `json:"parent_id"`
			Body       string `json:"body"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		c, err := s.Comment(req.Context(), contract.Comment{PostID: req.PathValue("id"), TargetKind: in.TargetKind, TargetID: in.TargetID, ParentID: in.ParentID, Body: in.Body})
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"comment": c})
		return nil
	}))

	r.Handle("GET "+base+"/posts/{id}/comments", h(func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.Comments(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"comments": list})
		return nil
	}))

	r.Handle("POST "+base+"/comments/{id}/resolve", h(func(w http.ResponseWriter, req *http.Request) error {
		resolved := true
		if req.ContentLength != 0 {
			var in struct {
				Resolved *bool `json:"resolved"`
			}
			if err := httpx.Decode(w, req, &in); err != nil {
				return err
			}
			if in.Resolved != nil {
				resolved = *in.Resolved
			}
		}
		if err := s.Resolve(req.Context(), req.PathValue("id"), resolved); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "resolved": resolved})
		return nil
	}))

	r.Handle("GET "+base+"/export.md", h(func(w http.ResponseWriter, req *http.Request) error {
		ids := req.URL.Query()["post_id"]
		var buf bytes.Buffer
		if err := s.ExportMarkdown(req.Context(), &buf, ids); err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+url.PathEscape("formsocial-vo-review.md")+`"`)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return nil
	}))
	return nil
}
