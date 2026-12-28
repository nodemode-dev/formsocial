package render

import (
	"context"
	"net/http"
	"os/exec"
	"runtime"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	jobKind     = "render.asset"
	jobParallel = 2
)

type Service struct {
	d *app.Deps
}

var _ contract.Rendering = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

func (s *Service) Tooling(ctx context.Context) (string, string, error) {
	ffmpeg, err := exec.LookPath(s.d.Config.FFmpeg)
	if err != nil && runtime.GOOS == "android" {
		return "", "", httpx.Fail(http.StatusServiceUnavailable, "ffmpeg_missing", "Mixing audio and rendering video need FFmpeg, which is not in this Android build. Writing, voice-over, review and publishing work here; mix and render on a computer, or install a FormSocial build that carries FFmpeg.")
	}
	if err != nil {
		return "", "", httpx.Fail(http.StatusServiceUnavailable, "ffmpeg_missing", "ffmpeg is not installed on the server. Install it (for example: sudo apt install ffmpeg, or brew install ffmpeg) or set FORMSOCIAL_FFMPEG to its path, then try again.")
	}
	ffprobe, err := exec.LookPath(s.d.Config.FFprobe)
	if err != nil {
		return "", "", httpx.Fail(http.StatusServiceUnavailable, "ffprobe_missing", "ffprobe is not installed on the server. It comes with ffmpeg: install ffmpeg (for example: sudo apt install ffmpeg, or brew install ffmpeg) or set FORMSOCIAL_FFPROBE to its path, then try again.")
	}
	return ffmpeg, ffprobe, nil
}

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "render" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	d.Services.Jobs.Register(jobKind, jobParallel, m.s.runJob)
	if q, ok := d.Services.Jobs.(interface {
		OnDrop(string, func(contract.Job))
	}); ok {
		q.OnDrop(jobKind, m.s.dropped)
	}
	m.s.routes(r)
	return nil
}
