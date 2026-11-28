package post

import (
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

var _ contract.Posts = (*Service)(nil)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "post" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	m.s.mount(r)
	return nil
}

func (s *Service) Measure(platformID, body, link string) (count, limit int) {
	return Measure(platformID, body, link)
}
