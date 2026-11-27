package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

type Middleware func(http.Handler) http.Handler

type Router struct {
	mux      *http.ServeMux
	mw       []Middleware
	log      *slog.Logger
	patterns []string
}

func NewRouter(log *slog.Logger) *Router {
	r := &Router{mux: http.NewServeMux(), log: log}
	r.Use(Recover(log), SecurityHeaders)
	r.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		Error(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	return r
}

func (r *Router) Use(m ...Middleware) { r.mw = append(r.mw, m...) }

func (r *Router) Patterns() []string { return append([]string(nil), r.patterns...) }

func (r *Router) Handle(pattern string, h http.Handler) {
	r.patterns = append(r.patterns, pattern)
	r.mux.Handle(pattern, h)
}

func (r *Router) HandleFunc(pattern string, h http.HandlerFunc) {
	r.Handle(pattern, h)
}

func (r *Router) Handler() http.Handler {
	var h http.Handler = r.mux
	for i := len(r.mw) - 1; i >= 0; i-- {
		h = r.mw[i](h)
	}
	return h
}

type Failure struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (f *Failure) Error() string { return f.Message }

func Fail(status int, code, message string) *Failure {
	return &Failure{Status: status, Code: code, Message: message}
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]any{"error": Failure{Code: code, Message: message}})
}

func Problem(w http.ResponseWriter, log *slog.Logger, err error) {
	var f *Failure
	if errors.As(err, &f) {
		Error(w, f.Status, f.Code, f.Message)
		return
	}
	if log != nil {
		log.Error("request failed", "err", err)
	}
	Error(w, http.StatusInternalServerError, "internal", "something went wrong on the server")
}

const maxBody = 4 << 20

func Decode(w http.ResponseWriter, r *http.Request, into any) error {
	body := http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		if errors.Is(err, io.EOF) {
			return Fail(http.StatusBadRequest, "empty_body", "the request has no body")
		}
		return Fail(http.StatusBadRequest, "bad_json", "the request body is not the JSON this endpoint takes")
	}
	return nil
}

type Func func(w http.ResponseWriter, r *http.Request) error

func Wrap(log *slog.Logger, f Func) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := f(w, r); err != nil {
			Problem(w, log, err)
		}
	})
}

func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					log.Error("panic in handler", "path", r.URL.Path, "value", v)
					Error(w, http.StatusInternalServerError, "internal", "something went wrong on the server")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
