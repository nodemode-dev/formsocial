package post

import (
	"net/http"
	"strconv"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const base = contract.RoutePosts

type createBody struct {
	AppID     string `json:"app_id"`
	Series    string `json:"series"`
	Title     string `json:"title"`
	Caption   string `json:"caption"`
	PublishAt int64  `json:"publish_at"`
}

type appBody struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Spoken   string `json:"spoken"`
	Position int    `json:"position"`
}

type measureBody struct {
	Platform string `json:"platform"`
	Body     string `json:"body"`
	Link     string `json:"link"`
}

func (s *Service) handle(r *httpx.Router, pattern string, f httpx.Func) {
	r.Handle(pattern, s.d.Services.Auth.Require(httpx.Wrap(s.d.Log, f)))
}

func ok(w http.ResponseWriter) {
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Service) mount(r *httpx.Router) {
	s.handle(r, "GET "+base+"/apps", func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.Apps(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"apps": list})
		return nil
	})
	s.handle(r, "PUT "+base+"/apps/{id}", func(w http.ResponseWriter, req *http.Request) error {
		var b appBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		a := contract.App{ID: req.PathValue("id"), Name: b.Name, Category: b.Category, Spoken: b.Spoken, Position: b.Position}
		if err := s.UpsertApp(req.Context(), a); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, a)
		return nil
	})
	s.handle(r, "GET "+base+"/platforms", func(w http.ResponseWriter, _ *http.Request) error {
		httpx.JSON(w, http.StatusOK, map[string]any{"platforms": Specs()})
		return nil
	})
	s.handle(r, "POST "+base+"/measure", func(w http.ResponseWriter, req *http.Request) error {
		var b measureBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		count, limit := Measure(b.Platform, b.Body, b.Link)
		httpx.JSON(w, http.StatusOK, map[string]any{"count": count, "limit": limit})
		return nil
	})
	s.handle(r, "GET "+base+"/summary", func(w http.ResponseWriter, req *http.Request) error {
		out, err := s.summary(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	s.handle(r, "GET "+base, func(w http.ResponseWriter, req *http.Request) error {
		q := req.URL.Query()
		f := contract.PostFilter{Status: q.Get("status"), AppID: q.Get("app_id"), Series: q.Get("series"), Query: q.Get("q"), After: q.Get("after")}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return httpx.Fail(http.StatusBadRequest, "bad_limit", "The limit must be a whole number of 1 or more.")
			}
			f.Limit = n
		}
		withVariants, withAssets, err := parseWith(q.Get("with"))
		if err != nil {
			return err
		}
		list, err := s.List(req.Context(), f)
		if err != nil {
			return err
		}
		if err := s.fillParts(req.Context(), list, withVariants, withAssets); err != nil {
			return err
		}
		next := ""
		want := f.Limit
		if want <= 0 {
			want = defaultLimit
		}
		if len(list) > 0 && len(list) >= min(want, maxLimit) {
			next = list[len(list)-1].ID
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"posts": list, "next": next})
		return nil
	})
	s.handle(r, "POST "+base, func(w http.ResponseWriter, req *http.Request) error {
		var b createBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		p, err := s.Create(req.Context(), contract.Post{AppID: b.AppID, Series: b.Series, Title: b.Title, Caption: b.Caption, PublishAt: b.PublishAt})
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, p)
		return nil
	})
	s.handle(r, "GET "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		p, err := s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	})
	s.handle(r, "PATCH "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		var patch contract.PostPatch
		if err := httpx.Decode(w, req, &patch); err != nil {
			return err
		}
		p, err := s.Update(req.Context(), req.PathValue("id"), patch)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	})
	s.handle(r, "DELETE "+base+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		if err := s.Delete(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		ok(w)
		return nil
	})
	s.handle(r, "POST "+base+"/{id}/status", func(w http.ResponseWriter, req *http.Request) error {
		var b struct {
			Status string `json:"status"`
			Rev    *int   `json:"rev"`
		}
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		p, err := s.setStatus(req.Context(), req.PathValue("id"), b.Status, b.Rev)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	})
	s.mountParts(r)
}
