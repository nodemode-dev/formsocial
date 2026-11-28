package voice

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type scriptBody struct {
	contract.TakeOptions
	Replace bool `json:"replace"`
}

type estimateReply struct {
	Characters   int      `json:"characters"`
	Beats        int      `json:"beats"`
	CreditsLeft  int64    `json:"credits_left"`
	CreditsKnown bool     `json:"credits_known"`
	VoiceID      string   `json:"voice_id"`
	VoiceName    string   `json:"voice_name"`
	ModelID      string   `json:"model_id"`
	CanRun       bool     `json:"can_run"`
	Problems     []string `json:"problems"`
}

func sentence(err error) (string, bool) {
	var f *httpx.Failure
	if errors.As(err, &f) {
		return f.Message, true
	}
	return "", false
}

func (s *Service) estimateScript(ctx context.Context, scriptID string, opt contract.TakeOptions) (estimateReply, error) {
	out := estimateReply{Problems: []string{}}
	scs, err := s.scripts()
	if err != nil {
		return out, err
	}
	sc, err := scs.Get(ctx, scriptID)
	if err != nil {
		return out, err
	}
	out.Beats, out.Characters = estimate(sc)
	if out.Beats == 0 {
		out.Problems = append(out.Problems, "This script has no lines to read. Add a line to a beat first.")
	}
	sp := s.svc().Speech
	configured := sp != nil && sp.Configured(ctx)
	if !configured {
		out.Problems = append(out.Problems, "ElevenLabs is not set up yet. Add your ElevenLabs key in Settings, then try again.")
	}
	if out.VoiceID, err = s.voiceFor(ctx, opt, sc); err != nil {
		msg, ok := sentence(err)
		if !ok {
			return out, err
		}
		out.Problems = append(out.Problems, msg)
	} else if sp != nil {
		if voices, err := sp.Voices(ctx, false); err == nil && len(voices) > 0 {
			for _, v := range voices {
				if v.ID == out.VoiceID {
					out.VoiceName = v.Name
				}
			}
			if out.VoiceName == "" {
				out.Problems = append(out.Problems, "The voice picked for this script is not among your ElevenLabs voices. Pick another voice.")
			}
		}
	}
	if out.ModelID, err = s.modelFor(ctx, opt, sc); err != nil {
		return out, err
	}
	if configured {
		if models, err := sp.Models(ctx); err == nil {
			for _, m := range models {
				if m.ID != out.ModelID || m.MaxCharacters <= 0 {
					continue
				}
				for _, b := range ordered(sc.Beats) {
					if spoken(b.Line) && utf8.RuneCountInString(b.Line) > m.MaxCharacters {
						out.Problems = append(out.Problems, fmt.Sprintf("Beat %d is longer than this model allows (%d characters). Shorten the line or pick another model.", b.Position, m.MaxCharacters))
					}
				}
			}
		}
		sub, err := sp.Subscription(ctx)
		if err != nil {
			msg, ok := sentence(err)
			if !ok {
				return out, err
			}
			out.Problems = append(out.Problems, msg)
		} else {
			out.CreditsLeft, out.CreditsKnown = sub.CreditsLeft, true
			if sub.CreditsLeft < int64(out.Characters) {
				out.Problems = append(out.Problems, fmt.Sprintf("This needs about %d credits, but your ElevenLabs plan has %d left. Wait for the reset or add credits, then try again.", out.Characters, sub.CreditsLeft))
			}
		}
	}
	out.CanRun = len(out.Problems) == 0
	return out, nil
}
