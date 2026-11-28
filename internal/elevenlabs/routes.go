package elevenlabs

import (
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type statusReply struct {
	Configured   bool                   `json:"configured"`
	Subscription *contract.Subscription `json:"subscription"`
	Error        string                 `json:"error"`
}

type favouriteBody struct {
	Favourite *bool `json:"favourite"`
}

func (s *Service) mount(r *httpx.Router, d *app.Deps) {
	need := d.Services.Auth.Require
	base := contract.RouteSpeech

	r.Handle("GET "+base+"/status", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		out := statusReply{Configured: s.Configured(req.Context())}
		if !out.Configured {
			out.Error = "No ElevenLabs key is set. Add your key in Settings."
			httpx.JSON(w, http.StatusOK, out)
			return nil
		}
		sub, err := s.Subscription(req.Context())
		if err != nil {
			var f *httpx.Failure
			if !errors.As(err, &f) {
				return err
			}
			out.Error = f.Message
		} else {
			out.Subscription = &sub
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})))

	r.Handle("GET "+base+"/voices", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		refresh := req.URL.Query().Get("refresh") == "1"
		list, err := s.Voices(req.Context(), refresh)
		if err != nil {
			return err
		}
		if list == nil {
			list = []contract.Voice{}
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"voices": list})
		return nil
	})))

	r.Handle("POST "+base+"/voices/{id}/favourite", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var body favouriteBody
		if err := httpx.Decode(w, req, &body); err != nil {
			return err
		}
		if body.Favourite == nil {
			return httpx.Fail(http.StatusBadRequest, "missing_favourite", "Say whether the voice is a favourite, with true or false.")
		}
		v, err := s.SetFavourite(req.Context(), req.PathValue("id"), *body.Favourite)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, v)
		return nil
	})))

	r.Handle("GET "+base+"/models", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if !s.Configured(req.Context()) {
			httpx.JSON(w, http.StatusOK, map[string]any{"models": builtInModels(), "source": "built_in", "error": ""})
			return nil
		}
		list, err := s.Models(req.Context())
		if err != nil {
			var f *httpx.Failure
			if !errors.As(err, &f) {
				return err
			}
			httpx.JSON(w, http.StatusOK, map[string]any{"models": builtInModels(), "source": "built_in", "error": f.Message})
			return nil
		}
		if list == nil {
			list = []contract.Model{}
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"models": list, "source": "live", "error": ""})
		return nil
	})))
}
