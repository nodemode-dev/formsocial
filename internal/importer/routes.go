package importer

import (
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "importer" }

type pathBody struct {
	Path string `json:"path"`
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	owner := d.Services.Auth.RequireOwner
	route := func(name string, run func(r *http.Request, path string) (contract.ImportReport, error)) {
		r.Handle("POST "+contract.RouteImport+"/"+name, owner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
			var in pathBody
			if err := httpx.Decode(w, req, &in); err != nil {
				return err
			}
			report, err := run(req, in.Path)
			if err != nil {
				return err
			}
			httpx.JSON(w, http.StatusOK, report)
			return nil
		})))
	}
	route("vo-scripts", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.VOScripts(req.Context(), path)
	})
	route("social-folder", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.SocialFolder(req.Context(), path)
	})
	route("post-kit", func(req *http.Request, path string) (contract.ImportReport, error) {
		return m.s.PostKit(req.Context(), path)
	})
	return nil
}
