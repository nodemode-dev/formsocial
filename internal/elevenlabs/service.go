package elevenlabs

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	cacheLife    = 10 * time.Minute
	requestLimit = 10 * time.Minute
)

type Service struct {
	d      *app.Deps
	http   *http.Client
	limits *limiter

	mu        sync.Mutex
	models    []contract.Model
	modelsAt  time.Time
	sizedAt   time.Time
	musicPaid bool
}

var _ contract.Speech = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{
		d:      d,
		http:   &http.Client{Timeout: requestLimit},
		limits: newLimiter(),
	}, nil
}

func (s *Service) base() string {
	b := strings.TrimRight(s.d.Config.ElevenLabsURL, "/")
	if b == "" {
		b = "https://api.elevenlabs.io"
	}
	return b
}

func (s *Service) key(ctx context.Context) string {
	if sec := s.d.Services.Secrets; sec != nil {
		v, found, err := sec.Get(ctx, contract.SecretElevenLabsKey)
		if err != nil {
			s.d.Log.Warn("could not read the stored ElevenLabs key; using the environment key if there is one")
		} else if found && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return strings.TrimSpace(s.d.Config.ElevenLabsKey)
}

func (s *Service) Configured(ctx context.Context) bool { return s.key(ctx) != "" }

func (s *Service) setting(ctx context.Context, name string) string {
	set := s.d.Services.Settings
	if set == nil {
		return ""
	}
	v, err := set.Get(ctx, name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func (s *Service) model(ctx context.Context, asked, setting, fallback string) string {
	if m := strings.TrimSpace(asked); m != "" {
		return m
	}
	if m := s.setting(ctx, setting); m != "" {
		return m
	}
	return fallback
}

type dictLocator struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

func (s *Service) dictionary(ctx context.Context) (dictLocator, bool) {
	raw := s.setting(ctx, contract.SettingDictionary)
	if raw == "" {
		return dictLocator{}, false
	}
	var loc dictLocator
	if err := json.Unmarshal([]byte(raw), &loc); err != nil || loc.ID == "" {
		return dictLocator{}, false
	}
	return loc, true
}

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "elevenlabs" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	m.s.mount(r, d)
	return nil
}
