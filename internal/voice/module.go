package voice

import (
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

var _ contract.VoiceWork = (*Service)(nil)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "voice" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	d.Services.Jobs.Register(KindBeat, 4, m.s.runBeat)
	d.Services.Jobs.Register(KindScript, 4, m.s.runScript)
	d.Services.Jobs.Register(KindSFX, 2, m.s.runSFX)
	d.Services.Jobs.Register(KindMusic, 1, m.s.runMusic)
	m.s.routes(r)
	return nil
}
