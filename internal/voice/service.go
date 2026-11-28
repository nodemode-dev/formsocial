package voice

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	KindBeat   = "voice.beat"
	KindScript = "voice.script"
	KindSFX    = "voice.sfx"
	KindMusic  = "voice.music"

	SettingDictionaryRules = "voice.dictionary_rules"

	provider       = "elevenlabs"
	fitToleranceMS = 40
	maxRefits      = 2
	speedMin       = 0.7
	speedMax       = 1.2
	stitchMaxIDs   = 3
	stitchMaxAgeMS = 2 * 60 * 60 * 1000
)

type Service struct {
	d *app.Deps
}

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

func (s *Service) svc() *contract.Services { return s.d.Services }

func (s *Service) ready(ctx context.Context) error {
	sp := s.svc().Speech
	if sp == nil || !sp.Configured(ctx) {
		return httpx.Fail(http.StatusConflict, "no_key", "ElevenLabs is not set up yet. Add your ElevenLabs key in Settings, then try again.")
	}
	return nil
}

func (s *Service) setting(ctx context.Context, name string) (string, error) {
	st := s.svc().Settings
	if st == nil {
		return "", nil
	}
	v, err := st.Get(ctx, name)
	if err != nil {
		var f *httpx.Failure
		if errors.As(err, &f) && f.Status == http.StatusNotFound {
			return "", nil
		}
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(v), nil
}

func (s *Service) publish(t contract.Take) {
	if ev := s.svc().Events; ev != nil {
		ev.Publish(contract.TopicTake, t)
	}
}

func userID(ctx context.Context) string {
	if p := contract.PrincipalFrom(ctx); p != nil {
		return p.UserID
	}
	return ""
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func spoken(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	return !strings.EqualFold(t, "(no VO)")
}
