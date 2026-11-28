package hook

import (
	"net/http"
	"strconv"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

var _ contract.Hooks = (*Service)(nil)

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "hook" }

func (m module) Stop() { m.s.Stop() }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	m.s.routes(r, d)
	m.s.Start()
	return nil
}

func limitOf(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return n
}

func (s *Service) routes(r *httpx.Router, d *app.Deps) {
	base := contract.RouteHooks
	out := base + "/out"
	in := base + "/in"
	auth := d.Services.Auth
	read := func(pattern string, f httpx.Func) { r.Handle(pattern, auth.Require(httpx.Wrap(d.Log, f))) }
	owner := func(pattern string, f httpx.Func) { r.Handle(pattern, auth.RequireOwner(httpx.Wrap(d.Log, f))) }

	read("GET "+base+"/events", func(w http.ResponseWriter, req *http.Request) error {
		httpx.JSON(w, http.StatusOK, map[string]any{"events": catalogue()})
		return nil
	})

	read("GET "+out, func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.Outbound(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"hooks": list})
		return nil
	})
	owner("POST "+out, func(w http.ResponseWriter, req *http.Request) error {
		var body outInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, secret, err := s.createOut(req.Context(), body)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"hook": h, "secret": secret})
		return nil
	})
	owner("PATCH "+out+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		var body outInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, err := s.updateOut(req.Context(), req.PathValue("id"), body)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"hook": h})
		return nil
	})
	owner("DELETE "+out+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		if err := s.deleteOut(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	owner("PUT "+out+"/{id}/secret", func(w http.ResponseWriter, req *http.Request) error {
		var body secretInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, shown, err := s.setOutSecret(req.Context(), req.PathValue("id"), body)
		if err != nil {
			return err
		}
		reply := map[string]any{"hook": h}
		if shown != "" {
			reply["secret"] = shown
		}
		httpx.JSON(w, http.StatusOK, reply)
		return nil
	})
	owner("POST "+out+"/{id}/test", func(w http.ResponseWriter, req *http.Request) error {
		dl, err := s.test(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"delivery": dl})
		return nil
	})
	read("GET "+out+"/{id}/deliveries", func(w http.ResponseWriter, req *http.Request) error {
		id := req.PathValue("id")
		if _, err := s.outHook(req.Context(), id); err != nil {
			return err
		}
		list, err := s.deliveries(req.Context(), id, "out", limitOf(req))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"deliveries": list})
		return nil
	})
	owner("POST "+base+"/deliveries/{id}/redeliver", func(w http.ResponseWriter, req *http.Request) error {
		dl, err := s.redeliver(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, map[string]any{"delivery": dl})
		return nil
	})

	read("GET "+in, func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.inbound(req.Context(), s.baseURL(req))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"hooks": list})
		return nil
	})
	owner("POST "+in, func(w http.ResponseWriter, req *http.Request) error {
		var body inInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, secret, err := s.createIn(req.Context(), s.baseURL(req), body)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, map[string]any{"hook": h, "secret": secret})
		return nil
	})
	owner("PATCH "+in+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		var body inInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, err := s.updateIn(req.Context(), req.PathValue("id"), s.baseURL(req), body)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"hook": h})
		return nil
	})
	owner("DELETE "+in+"/{id}", func(w http.ResponseWriter, req *http.Request) error {
		if err := s.deleteIn(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	owner("PUT "+in+"/{id}/secret", func(w http.ResponseWriter, req *http.Request) error {
		var body secretInput
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		h, shown, err := s.setInSecret(req.Context(), req.PathValue("id"), s.baseURL(req), body)
		if err != nil {
			return err
		}
		reply := map[string]any{"hook": h}
		if shown != "" {
			reply["secret"] = shown
		}
		httpx.JSON(w, http.StatusOK, reply)
		return nil
	})
	read("GET "+in+"/{id}/deliveries", func(w http.ResponseWriter, req *http.Request) error {
		id := req.PathValue("id")
		if _, err := s.inHook(req.Context(), id, ""); err != nil {
			return err
		}
		list, err := s.deliveries(req.Context(), id, "in", limitOf(req))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"deliveries": list})
		return nil
	})

	r.Handle("POST "+contract.RouteHookIn+"/{id}", httpx.Wrap(d.Log, s.receive))
}
