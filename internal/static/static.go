package static

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{}

func Module() app.Module { return module{} }

func (module) ID() string { return "static" }

const notBuilt = "FormSocial is running, but this binary carries no web client. Build it with ./build_app, or run ./formsocial for the development client on port 5760.\n"

func (module) Mount(r *httpx.Router, d *app.Deps) error {
	index, err := fs.ReadFile(d.Dist, "index.html")
	built := err == nil
	files := http.FileServerFS(d.Dist)
	r.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			httpx.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "this address only answers GET")
			return
		}
		if !built {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(notBuilt))
			return
		}
		name := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
		if name != "" && name != "index.html" {
			if info, err := fs.Stat(d.Dist, name); err == nil && !info.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, req)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
	return nil
}
