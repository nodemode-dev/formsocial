package graph

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type recipeBody struct {
	Rev         int                  `json:"rev"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	TriggerKind string               `json:"trigger_kind"`
	Graph       contract.RecipeGraph `json:"graph"`
	Enabled     bool                 `json:"enabled"`
}

func (s *Service) mount(r *httpx.Router) {
	d := s.d
	base := contract.RouteRecipes
	auth := d.Services.Auth
	h := func(f httpx.Func) http.Handler { return auth.Require(httpx.Wrap(d.Log, f)) }
	own := func(f httpx.Func) http.Handler { return auth.RequireOwner(httpx.Wrap(d.Log, f)) }
	recipe := func(w http.ResponseWriter, status int, rec contract.Recipe, err error) error {
		if err != nil {
			return err
		}
		httpx.JSON(w, status, map[string]any{"recipe": rec})
		return nil
	}
	run := func(w http.ResponseWriter, status int, rn contract.Run, err error) error {
		if err != nil {
			return err
		}
		httpx.JSON(w, status, map[string]any{"run": rn})
		return nil
	}

	r.Handle("GET "+base, h(func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.List(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"recipes": list})
		return nil
	}))
	r.Handle("POST "+base, own(func(w http.ResponseWriter, req *http.Request) error {
		var in recipeBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		rec, err := s.Save(req.Context(), contract.Recipe{Name: in.Name, Description: in.Description, TriggerKind: in.TriggerKind, Graph: in.Graph, Enabled: in.Enabled})
		return recipe(w, http.StatusCreated, rec, err)
	}))
	r.Handle("GET "+base+"/step-kinds", h(func(w http.ResponseWriter, req *http.Request) error {
		httpx.JSON(w, http.StatusOK, map[string]any{"step_kinds": s.StepKinds()})
		return nil
	}))
	r.Handle("GET "+base+"/triggers", h(func(w http.ResponseWriter, req *http.Request) error {
		httpx.JSON(w, http.StatusOK, map[string]any{"triggers": s.Triggers()})
		return nil
	}))
	r.Handle("POST "+base+"/validate", h(func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			TriggerKind string               `json:"trigger_kind"`
			Graph       contract.RecipeGraph `json:"graph"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		kind := in.TriggerKind
		if kind == "" {
			kind = in.Graph.Trigger["kind"]
		}
		probs := Check(kind, in.Graph, true)
		if probs == nil {
			probs = []Problem{}
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": len(probs) == 0, "problems": probs})
		return nil
	}))
	r.Handle("GET "+base+"/runs", h(func(w http.ResponseWriter, req *http.Request) error {
		q := req.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		list, err := s.Runs(req.Context(), q.Get("recipe_id"), q.Get("post_id"), limit)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"runs": list})
		return nil
	}))
	r.Handle("GET "+base+"/runs/{id}", h(func(w http.ResponseWriter, req *http.Request) error {
		rn, err := s.Run(req.Context(), req.PathValue("id"))
		return run(w, http.StatusOK, rn, err)
	}))
	r.Handle("GET "+base+"/runs/{id}/log", h(func(w http.ResponseWriter, req *http.Request) error {
		text, err := s.Log(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, err = w.Write([]byte(text))
		return err
	}))
	r.Handle("POST "+base+"/runs/{id}/cancel", h(func(w http.ResponseWriter, req *http.Request) error {
		rn, err := s.Cancel(req.Context(), req.PathValue("id"))
		return run(w, http.StatusOK, rn, err)
	}))
	r.Handle("POST "+base+"/runs/{id}/steps/{stepId}/retry", h(func(w http.ResponseWriter, req *http.Request) error {
		rn, err := s.RetryStep(req.Context(), req.PathValue("id"), req.PathValue("stepId"))
		return run(w, http.StatusOK, rn, err)
	}))
	r.Handle("GET "+base+"/{id}", h(func(w http.ResponseWriter, req *http.Request) error {
		rec, err := s.Get(req.Context(), req.PathValue("id"))
		return recipe(w, http.StatusOK, rec, err)
	}))
	r.Handle("PUT "+base+"/{id}", own(func(w http.ResponseWriter, req *http.Request) error {
		var in recipeBody
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if in.Rev < 1 {
			return httpx.Fail(http.StatusBadRequest, "rev_needed", "Send the recipe's rev with your change, so FormSocial can tell whether someone else changed it first.")
		}
		rec, err := s.Save(req.Context(), contract.Recipe{ID: req.PathValue("id"), Rev: in.Rev, Name: in.Name, Description: in.Description, TriggerKind: in.TriggerKind, Graph: in.Graph, Enabled: in.Enabled})
		return recipe(w, http.StatusOK, rec, err)
	}))
	r.Handle("DELETE "+base+"/{id}", own(func(w http.ResponseWriter, req *http.Request) error {
		rec, deleted, err := s.Delete(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		body := map[string]any{"ok": true, "deleted": deleted}
		if !deleted {
			body["recipe"] = rec
			body["message"] = "Built-in recipes cannot be deleted, so this one was turned off instead."
		}
		httpx.JSON(w, http.StatusOK, body)
		return nil
	}))
	for _, on := range []bool{true, false} {
		verb := "disable"
		if on {
			verb = "enable"
		}
		r.Handle("POST "+base+"/{id}/"+verb, own(func(w http.ResponseWriter, req *http.Request) error {
			rec, err := s.SetEnabled(req.Context(), req.PathValue("id"), on)
			return recipe(w, http.StatusOK, rec, err)
		}))
	}
	r.Handle("POST "+base+"/{id}/reset", own(func(w http.ResponseWriter, req *http.Request) error {
		rec, err := s.Reset(req.Context(), req.PathValue("id"))
		return recipe(w, http.StatusOK, rec, err)
	}))
	r.Handle("POST "+base+"/{id}/run", h(func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			PostID  string            `json:"post_id"`
			Payload map[string]string `json:"payload"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		rn, err := s.Start(req.Context(), req.PathValue("id"), strings.TrimSpace(in.PostID), in.Payload)
		return run(w, http.StatusAccepted, rn, err)
	}))
}
