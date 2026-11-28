package voice

import (
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type dictionaryBody struct {
	Rules []contract.DictionaryRule `json:"rules"`
}

func decodeOptional(w http.ResponseWriter, r *http.Request, into any) error {
	if r.ContentLength == 0 {
		return nil
	}
	err := httpx.Decode(w, r, into)
	var f *httpx.Failure
	if errors.As(err, &f) && f.Code == "empty_body" {
		return nil
	}
	return err
}

func (s *Service) routes(r *httpx.Router) {
	base := contract.RouteVoice
	need := s.d.Services.Auth.Require
	handle := func(pattern string, f httpx.Func) {
		r.Handle(pattern, need(httpx.Wrap(s.d.Log, f)))
	}

	handle("POST "+base+"/beats/{id}/generate", func(w http.ResponseWriter, req *http.Request) error {
		var opt contract.TakeOptions
		if err := decodeOptional(w, req, &opt); err != nil {
			return err
		}
		j, err := s.GenerateBeat(req.Context(), req.PathValue("id"), opt)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})

	handle("POST "+base+"/scripts/{id}/generate", func(w http.ResponseWriter, req *http.Request) error {
		var body scriptBody
		if err := decodeOptional(w, req, &body); err != nil {
			return err
		}
		j, err := s.generateScript(req.Context(), req.PathValue("id"), body.TakeOptions, body.Replace)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})

	handle("GET "+base+"/scripts/{id}/estimate", func(w http.ResponseWriter, req *http.Request) error {
		q := req.URL.Query()
		out, err := s.estimateScript(req.Context(), req.PathValue("id"), contract.TakeOptions{VoiceID: q.Get("voice_id"), ModelID: q.Get("model_id")})
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})

	handle("POST "+base+"/posts/{id}/sfx", func(w http.ResponseWriter, req *http.Request) error {
		var b sfxBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		j, err := s.GenerateSFX(req.Context(), req.PathValue("id"), contract.SFXRequest(b))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})

	handle("POST "+base+"/posts/{id}/music", func(w http.ResponseWriter, req *http.Request) error {
		var b musicBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		j, err := s.GenerateMusic(req.Context(), req.PathValue("id"), contract.MusicRequest(b))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})

	handle("GET "+base+"/takes", func(w http.ResponseWriter, req *http.Request) error {
		q := req.URL.Query()
		list, err := s.Takes(req.Context(), q.Get("script_id"), q.Get("post_id"), q.Get("kind"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"takes": list})
		return nil
	})

	handle("GET "+base+"/takes/{id}", func(w http.ResponseWriter, req *http.Request) error {
		t, err := s.Take(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, t)
		return nil
	})

	handle("POST "+base+"/takes/{id}/choose", func(w http.ResponseWriter, req *http.Request) error {
		id := req.PathValue("id")
		if err := s.Choose(req.Context(), id); err != nil {
			return err
		}
		t, err := s.Take(req.Context(), id)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, t)
		return nil
	})

	handle("POST "+base+"/takes/{id}/reject", func(w http.ResponseWriter, req *http.Request) error {
		id := req.PathValue("id")
		if err := s.Reject(req.Context(), id); err != nil {
			return err
		}
		t, err := s.Take(req.Context(), id)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, t)
		return nil
	})

	handle("GET "+base+"/dictionary", func(w http.ResponseWriter, req *http.Request) error {
		rules, err := s.Dictionary(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"rules": rules})
		return nil
	})

	handle("PUT "+base+"/dictionary", func(w http.ResponseWriter, req *http.Request) error {
		var b dictionaryBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		synced, err := s.saveDictionary(req.Context(), b.Rules)
		if err != nil {
			return err
		}
		rules, err := s.Dictionary(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"rules": rules, "synced": synced})
		return nil
	})

	handle("GET "+base+"/usage", func(w http.ResponseWriter, req *http.Request) error {
		u, err := s.usage(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, u)
		return nil
	})
}
