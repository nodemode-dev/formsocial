package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type beatPayload struct {
	BeatID  string               `json:"beat_id"`
	Options contract.TakeOptions `json:"options"`
}

type attempt struct {
	Speed     float64 `json:"speed"`
	SpokenMS  int64   `json:"spoken_ms"`
	OverrunMS int64   `json:"overrun_ms"`
	Credits   int64   `json:"credits"`
	RequestID string  `json:"request_id"`
}

type beatOutcome struct {
	BeatID   string         `json:"beat_id"`
	Position int            `json:"position"`
	Skipped  bool           `json:"skipped,omitempty"`
	Failed   bool           `json:"failed,omitempty"`
	Note     string         `json:"note,omitempty"`
	Take     *contract.Take `json:"take,omitempty"`
	Attempts []attempt      `json:"attempts,omitempty"`
}

func (s *Service) scripts() (contract.Scripts, error) {
	sc := s.svc().Scripts
	if sc == nil {
		return nil, fmt.Errorf("the scripts service is not running")
	}
	return sc, nil
}

func (s *Service) voiceFor(ctx context.Context, opt contract.TakeOptions, sc contract.Script) (string, error) {
	if opt.VoiceID != "" {
		return opt.VoiceID, nil
	}
	if sc.VoiceID != "" {
		return sc.VoiceID, nil
	}
	v, err := s.setting(ctx, contract.SettingVoiceDefault)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", httpx.Fail(http.StatusConflict, "no_voice", "No voice is picked. Choose a voice for this script, or set a default voice in Settings.")
	}
	return v, nil
}

func (s *Service) modelFor(ctx context.Context, opt contract.TakeOptions, sc contract.Script) (string, error) {
	if opt.ModelID != "" {
		return opt.ModelID, nil
	}
	if sc.ModelID != "" {
		return sc.ModelID, nil
	}
	v, err := s.setting(ctx, contract.SettingModelSpeech)
	if err != nil || v != "" {
		return v, err
	}
	return contract.DefaultModelSpeech, nil
}

func (s *Service) canSetSpeed(ctx context.Context, modelID string) bool {
	models, err := s.svc().Speech.Models(ctx)
	if err != nil {
		return false
	}
	for _, m := range models {
		if m.ID == modelID {
			return m.CanSetSpeed
		}
	}
	return false
}

func (s *Service) GenerateBeat(ctx context.Context, beatID string, opt contract.TakeOptions) (contract.Job, error) {
	if err := s.ready(ctx); err != nil {
		return contract.Job{}, err
	}
	scs, err := s.scripts()
	if err != nil {
		return contract.Job{}, err
	}
	b, err := scs.Beat(ctx, beatID)
	if err != nil {
		return contract.Job{}, err
	}
	sc, err := scs.Get(ctx, b.ScriptID)
	if err != nil {
		return contract.Job{}, err
	}
	if _, err := s.voiceFor(ctx, opt, sc); err != nil {
		return contract.Job{}, err
	}
	if err := checkSettings(opt.Settings); err != nil {
		return contract.Job{}, err
	}
	return s.svc().Jobs.Enqueue(ctx, KindBeat, beatPayload{BeatID: beatID, Options: opt})
}

func (s *Service) runBeat(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var p beatPayload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil, err
	}
	scs, err := s.scripts()
	if err != nil {
		return nil, err
	}
	b, err := scs.Beat(ctx, p.BeatID)
	if err != nil {
		return nil, err
	}
	sc, err := scs.Get(ctx, b.ScriptID)
	if err != nil {
		return nil, err
	}
	var prev []string
	beats := ordered(sc.Beats)
	for i := range beats {
		if beats[i].ID == b.ID {
			for j := i - 1; j >= 0 && len(prev) < 1; j-- {
				if spoken(beats[j].Line) {
					if rid := s.recentRequestID(ctx, beats[j].TakeID); rid != "" {
						prev = append(prev, rid)
					}
					break
				}
			}
		}
	}
	report(0.1, "Reading the line.")
	out, err := s.voiceBeat(ctx, sc, b, p.Options, prev)
	if err != nil {
		return nil, err
	}
	report(1, out.Note)
	return out, nil
}

func (s *Service) voiceBeat(ctx context.Context, sc contract.Script, b contract.Beat, opt contract.TakeOptions, prevIDs []string) (beatOutcome, error) {
	out := beatOutcome{BeatID: b.ID, Position: b.Position}
	if !spoken(b.Line) {
		out.Skipped = true
		out.Note = fmt.Sprintf("Beat %d has no line to read, so it was skipped.", b.Position)
		return out, nil
	}
	voiceID, err := s.voiceFor(ctx, opt, sc)
	if err != nil {
		return out, err
	}
	modelID, err := s.modelFor(ctx, opt, sc)
	if err != nil {
		return out, err
	}
	window := b.EndMS - b.StartMS
	settings := contract.VoiceSettings{}
	if opt.Settings != nil {
		settings = *opt.Settings
	}
	speed := 1.0
	if settings.Speed != nil {
		speed = *settings.Speed
	}
	prevText, nextText := neighbours(sc, b.ID)
	if modelID == "eleven_v3" {
		prevIDs = nil
	}
	if len(prevIDs) > stitchMaxIDs {
		prevIDs = prevIDs[len(prevIDs)-stitchMaxIDs:]
	}
	take := contract.Take{ID: store.NewID(), Kind: "voice", ScriptID: sc.ID, BeatID: b.ID, PostID: sc.PostID, Prompt: b.Line, VoiceID: voiceID, ModelID: modelID, WindowMS: window}
	var spent []spend
	speak := func(sp float64, fixed bool) (contract.Audio, attempt, error) {
		st := settings
		if fixed || settings.Speed != nil {
			v := sp
			st.Speed = &v
		}
		audio, err := s.svc().Speech.Speak(ctx, contract.SpeakRequest{Text: b.Line, VoiceID: voiceID, ModelID: modelID, Settings: st, Seed: opt.Seed, PreviousText: prevText, NextText: nextText, PreviousIDs: prevIDs})
		if err != nil {
			return audio, attempt{}, err
		}
		kind := "voice"
		if fixed {
			kind = "voice_fit"
		}
		spent = append(spent, spend{Kind: kind, Credits: audio.Credits, RequestID: audio.RequestID})
		got := measure(audio.Alignment, audio.DurationMS)
		return audio, attempt{Speed: sp, SpokenMS: got, OverrunMS: got - window, Credits: audio.Credits, RequestID: audio.RequestID}, nil
	}
	audio, at, err := speak(speed, false)
	if err != nil {
		take.Status, take.Error = "failed", failText(err)
		saved, serr := s.saveTake(ctx, take, nil, spent)
		if serr == nil {
			out.Take = &saved
		}
		return out, err
	}
	out.Attempts = append(out.Attempts, at)
	note := ""
	if opt.Fit && window > 0 && at.OverrunMS > fitToleranceMS {
		if !s.canSetSpeed(ctx, modelID) {
			note = fmt.Sprintf("This model cannot change speed, so beat %d was kept as read. It is %d ms longer than its window.", b.Position, at.OverrunMS)
		}
		for refit := 0; refit < maxRefits && note == "" && at.OverrunMS > fitToleranceMS; refit++ {
			need := neededSpeed(at.Speed, at.SpokenMS, window)
			if need <= at.Speed+0.001 {
				break
			}
			a2, at2, err := speak(need, true)
			if err != nil {
				note = "A faster read failed, so the first read was kept."
				break
			}
			audio, at = a2, at2
			out.Attempts = append(out.Attempts, at)
		}
	}
	take.Alignment = audio.Alignment
	take.DurationMS = audio.DurationMS
	if take.DurationMS == 0 && len(audio.Alignment) > 0 {
		take.DurationMS = audio.Alignment[len(audio.Alignment)-1].EndMS
	}
	if window > 0 && at.OverrunMS > 0 {
		take.OverrunMS = at.OverrunMS
	}
	take.RequestID = audio.RequestID
	for _, sp := range spent {
		take.Credits += sp.Credits
	}
	ext := audio.Ext
	if ext == "" {
		ext = "mp3"
	}
	name := fmt.Sprintf("vo-%d-%d-%s.%s", sc.Seq, b.Position, take.ID, ext)
	params := map[string]any{"speed": at.Speed, "attempts": len(out.Attempts), "fit": opt.Fit, "previous_request_ids": prevIDs}
	asset, err := s.svc().Media.ImportReader(ctx, bytes.NewReader(audio.Data), name, "generated")
	if err != nil {
		take.Status, take.Error = "failed", "The audio was made but could not be saved. Try again."
		saved, serr := s.saveTake(ctx, take, params, spent)
		if serr == nil {
			out.Take = &saved
		}
		return out, err
	}
	take.AssetID = asset.ID
	take.Status = "ready"
	saved, err := s.saveTake(ctx, take, params, spent)
	if err != nil {
		return out, err
	}
	saved.Alignment = nil
	out.Take = &saved
	switch {
	case note != "":
		out.Note = note
	case window > 0 && take.OverrunMS > fitToleranceMS:
		out.Note = fmt.Sprintf("Beat %d is %d ms longer than its %d ms window.", b.Position, take.OverrunMS, window)
	default:
		out.Note = fmt.Sprintf("Beat %d is ready.", b.Position)
	}
	return out, nil
}

func failText(err error) string {
	var f *httpx.Failure
	if errors.As(err, &f) {
		return f.Message
	}
	return "ElevenLabs could not make this take. Try again in a moment."
}
