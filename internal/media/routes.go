package media

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const maxUpload = 2 << 30

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "media" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	need := d.Services.Auth.Require
	base := contract.RouteMedia
	r.Handle("POST "+base, need(httpx.Wrap(d.Log, s.upload)))
	r.Handle("GET "+base, need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
		list, err := s.List(req.Context(), req.URL.Query().Get("kind"), limit, req.URL.Query().Get("after"))
		if err != nil {
			return err
		}
		next := ""
		if limit <= 0 || limit > 200 {
			limit = 50
		}
		if len(list) == limit {
			next = list[len(list)-1].ID
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"assets": list, "next": next})
		return nil
	})))
	r.Handle("GET "+base+"/{id}", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		a, err := s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, a)
		return nil
	})))
	r.Handle("GET "+base+"/{id}/file", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		a, err := s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		path, err := s.Path(req.Context(), a.ID)
		if err != nil {
			return err
		}
		return serve(w, req, path, a.Mime, a.Name)
	})))
	r.Handle("GET "+base+"/{id}/poster", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		a, err := s.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		if a.Kind == "image" {
			path, err := s.Path(req.Context(), a.ID)
			if err != nil {
				return err
			}
			return serve(w, req, path, a.Mime, a.Name)
		}
		p, err := s.PosterPath(req.Context(), a.ID)
		if err != nil {
			return err
		}
		if p == "" {
			return httpx.Fail(http.StatusNotFound, "no_poster", "this file has no preview picture")
		}
		return serve(w, req, p, "image/jpeg", "")
	})))
	r.Handle("DELETE "+base+"/{id}", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if err := s.Delete(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})))
	return nil
}

func mediaDisposition(name string) string {
	if name == "" {
		return ""
	}
	return mime.FormatMediaType("inline", map[string]string{"filename": name})
}

func serve(w http.ResponseWriter, req *http.Request, path, contentType, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return httpx.Fail(http.StatusNotFound, "file_missing", "the file is no longer on the server's disk")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if disposition := mediaDisposition(name); disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; img-src 'self'; style-src 'unsafe-inline'; sandbox allow-same-origin")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, req, name, st.ModTime().Truncate(time.Second), f)
	return nil
}

func (s *Service) upload(w http.ResponseWriter, req *http.Request) error {
	req.Body = http.MaxBytesReader(w, req.Body, maxUpload+(1<<20))
	mr, err := req.MultipartReader()
	if err != nil {
		return httpx.Fail(http.StatusBadRequest, "not_multipart", "send the file as a form upload with the field name file")
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return httpx.Fail(http.StatusRequestEntityTooLarge, "too_big", "that file is larger than 2 GB")
			}
			return httpx.Fail(http.StatusBadRequest, "no_file", "no file was sent. Use the field name file")
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}
		a, warn, err := s.ImportReaderWarn(req.Context(), part, part.FileName(), "upload")
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return httpx.Fail(http.StatusRequestEntityTooLarge, "too_big", "that file is larger than 2 GB")
			}
			return err
		}
		out := map[string]any{"asset": a}
		if warn != "" {
			out["warning"] = warn
		}
		httpx.JSON(w, http.StatusCreated, out)
		return nil
	}
}
