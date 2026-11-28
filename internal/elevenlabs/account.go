package elevenlabs

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type tierLimits struct {
	name   string
	speech int
	music  int
	sfx    int
}

var tierTable = []tierLimits{
	{"free", 2, 0, 4},
	{"starter", 3, 2, 4},
	{"creator", 5, 2, 6},
	{"pro", 10, 2, 6},
	{"scale", 15, 5, 8},
	{"business", 15, 5, 8},
	{"enterprise", 15, 5, 8},
}

func limitsFor(tier, status string) tierLimits {
	t := strings.ToLower(strings.TrimSpace(tier))
	if t == "" && strings.HasPrefix(strings.ToLower(status), "free") {
		t = "free"
	}
	for _, row := range tierTable {
		if strings.HasPrefix(t, row.name) {
			return row
		}
	}
	return tierLimits{name: "", speech: 2, music: 0, sfx: 4}
}

type subscriptionBody struct {
	Tier          string `json:"tier"`
	Status        string `json:"status"`
	CharCount     int64  `json:"character_count"`
	CharLimit     int64  `json:"character_limit"`
	NextResetUnix *int64 `json:"next_character_count_reset_unix"`
}

func (s *Service) Subscription(ctx context.Context) (contract.Subscription, error) {
	rep, err := s.call(ctx, http.MethodGet, "/v1/user/subscription", nil, nil)
	if err != nil {
		return contract.Subscription{}, err
	}
	var b subscriptionBody
	if err := decode(rep, &b); err != nil {
		return contract.Subscription{}, err
	}
	lim := limitsFor(b.Tier, b.Status)
	if lim.name == "" {
		s.d.Log.Warn("unknown ElevenLabs tier; using the free tier limits", "tier", b.Tier)
	}
	left := b.CharLimit - b.CharCount
	if left < 0 {
		left = 0
	}
	sub := contract.Subscription{
		Tier:           b.Tier,
		Status:         b.Status,
		CreditsUsed:    b.CharCount,
		CreditsLimit:   b.CharLimit,
		CreditsLeft:    left,
		SpeechParallel: lim.speech,
		MusicParallel:  lim.music,
		SFXParallel:    lim.sfx,
		MusicAllowed:   lim.name != "free" && lim.music > 0 && b.Status != "free" && b.Status != "free_disabled",
	}
	if b.NextResetUnix != nil {
		sub.ResetsAt = *b.NextResetUnix * 1000
	}
	s.limits.resize(kindSpeech, sub.SpeechParallel)
	s.limits.resize(kindMusic, sub.MusicParallel)
	s.limits.resize(kindSFX, sub.SFXParallel)
	s.mu.Lock()
	s.sizedAt = time.Now()
	s.musicPaid = sub.MusicAllowed
	s.mu.Unlock()
	return sub, nil
}

func (s *Service) sized(ctx context.Context) (musicAllowed bool, err error) {
	s.mu.Lock()
	fresh := !s.sizedAt.IsZero() && time.Since(s.sizedAt) < cacheLife
	paid := s.musicPaid
	s.mu.Unlock()
	if fresh {
		return paid, nil
	}
	sub, err := s.Subscription(ctx)
	if err != nil {
		return false, err
	}
	return sub.MusicAllowed, nil
}

type modelBody struct {
	ModelID      string `json:"model_id"`
	Name         string `json:"name"`
	CanTTS       bool   `json:"can_do_text_to_speech"`
	MaxTextChars int    `json:"maximum_text_length_per_request"`
}

func noSpeedModel(id string) bool {
	return id == "eleven_v4" || id == "eleven_v4_turbo"
}

func (s *Service) Models(ctx context.Context) ([]contract.Model, error) {
	s.mu.Lock()
	if s.models != nil && time.Since(s.modelsAt) < cacheLife {
		out := append([]contract.Model(nil), s.models...)
		s.mu.Unlock()
		return out, nil
	}
	s.mu.Unlock()
	rep, err := s.call(ctx, http.MethodGet, "/v1/models", nil, nil)
	if err != nil {
		return nil, err
	}
	var list []modelBody
	if err := decode(rep, &list); err != nil {
		return nil, err
	}
	out := make([]contract.Model, 0, len(list))
	for _, m := range list {
		out = append(out, contract.Model{
			ID:            m.ModelID,
			Name:          m.Name,
			MaxCharacters: m.MaxTextChars,
			CanSpeak:      m.CanTTS,
			CanSetSpeed:   m.CanTTS && !noSpeedModel(m.ModelID),
		})
	}
	s.mu.Lock()
	s.models = out
	s.modelsAt = time.Now()
	s.mu.Unlock()
	return append([]contract.Model(nil), out...), nil
}

func (s *Service) cachedModel(id string) (contract.Model, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.models {
		if m.ID == id {
			return m, true
		}
	}
	return contract.Model{}, false
}
