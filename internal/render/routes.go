package render

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type renderView struct {
	contract.Render
	Command string `json:"command"`
}

func (s *Service) routes(r *httpx.Router) {
	base := contract.RouteRender
	need := s.d.Services.Auth.Require
	handle := func(pattern string, f httpx.Func) {
		r.Handle(pattern, need(httpx.Wrap(s.d.Log, f)))
	}
	handle("GET "+base+"/tooling", func(w http.ResponseWriter, req *http.Request) error {
		ffmpeg, ffprobe, err := s.Tooling(req.Context())
		out := map[string]any{"ready": err == nil, "ffmpeg": ffmpeg, "ffprobe": ffprobe, "message": ""}
		if err != nil {
			out["message"] = err.Error()
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	handle("GET "+base+"/posts/{id}/mix", func(w http.ResponseWriter, req *http.Request) error {
		m, err := s.Mix(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, m)
		return nil
	})
	handle("PUT "+base+"/posts/{id}/mix", func(w http.ResponseWriter, req *http.Request) error {
		var m contract.Mix
		if err := httpx.Decode(w, req, &m); err != nil {
			return err
		}
		id := req.PathValue("id")
		if m.PostID != "" && m.PostID != id {
			return httpx.Fail(http.StatusBadRequest, "wrong_post", "The mix in the body belongs to a different post.")
		}
		m.PostID = id
		saved, err := s.SaveMix(req.Context(), m)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, saved)
		return nil
	})
	handle("POST "+base+"/posts/{id}", func(w http.ResponseWriter, req *http.Request) error {
		force, err := readForce(w, req)
		if err != nil {
			return err
		}
		jobs, same, err := s.renderPostUnlessSame(req.Context(), req.PathValue("id"), force)
		if err != nil && len(jobs) == 0 && len(same) == 0 {
			return err
		}
		if len(jobs) > 0 {
			if rerr := s.d.Services.Posts.ReviewAgain(req.Context(), req.PathValue("id")); rerr != nil {
				return rerr
			}
		}
		out := map[string]any{"jobs": jobs, "unchanged": same, "error": ""}
		if err != nil {
			out["error"] = err.Error()
		}
		httpx.JSON(w, http.StatusAccepted, out)
		return nil
	})
	handle("POST "+base+"/posts/{id}/assets/{assetId}", func(w http.ResponseWriter, req *http.Request) error {
		force, err := readForce(w, req)
		if err != nil {
			return err
		}
		if !force {
			r, same, err := s.unchanged(req.Context(), req.PathValue("id"), req.PathValue("assetId"))
			if err != nil {
				return err
			}
			if same {
				httpx.JSON(w, http.StatusOK, unchangedView{Render: r, Unchanged: true, Note: unchangedNote})
				return nil
			}
		}
		j, err := s.RenderAsset(req.Context(), req.PathValue("id"), req.PathValue("assetId"))
		if err != nil {
			return err
		}
		if err := s.d.Services.Posts.ReviewAgain(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusAccepted, j)
		return nil
	})
	handle("GET "+base+"/posts/{id}", func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.Renders(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		views := make([]renderView, 0, len(list))
		for _, x := range list {
			views = append(views, renderView{Render: x, Command: s.command(req.Context(), x.ID)})
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"renders": views})
		return nil
	})
	subtitles := func(name, mime string) httpx.Func {
		return func(w http.ResponseWriter, req *http.Request) error {
			rd, err := s.getRender(req.Context(), req.PathValue("id"))
			if err != nil {
				return err
			}
			body, err := os.ReadFile(filepath.Join(s.renderDir(rd.ID), name))
			if errors.Is(err, os.ErrNotExist) {
				return httpx.Fail(http.StatusNotFound, "no_subtitles", "This render has no subtitles yet. They are written when a render with a script finishes.")
			}
			if err != nil {
				return err
			}
			w.Header().Set("Content-Type", mime)
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
			w.Header().Set("Cache-Control", "no-store")
			_, err = w.Write(body)
			return err
		}
	}
	handle("GET "+base+"/renders/{id}/subtitles.vtt", subtitles("subtitles.vtt", "text/vtt; charset=utf-8"))
	handle("GET "+base+"/renders/{id}/subtitles.srt", subtitles("subtitles.srt", "application/x-subrip; charset=utf-8"))
	handle("POST "+base+"/posts/{id}/assets/{assetId}/fmc", func(w http.ResponseWriter, req *http.Request) error {
		path, err := s.ExportFMC(req.Context(), req.PathValue("id"), req.PathValue("assetId"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"path": path})
		return nil
	})
}
