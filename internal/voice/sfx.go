package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type sfxBody struct {
	Text            string  `json:"text"`
	DurationSeconds float64 `json:"duration_seconds"`
	PromptInfluence float64 `json:"prompt_influence"`
	Loop            bool    `json:"loop"`
	OutputFormat    string  `json:"output_format"`
}

type musicBody struct {
	Prompt       string `json:"prompt"`
	LengthMS     int64  `json:"length_ms"`
	Instrumental bool   `json:"instrumental"`
	Seed         *int   `json:"seed,omitempty"`
	OutputFormat string `json:"output_format"`
}

type sfxPayload struct {
	PostID  string  `json:"post_id"`
	Request sfxBody `json:"request"`
}

type musicPayload struct {
	PostID  string    `json:"post_id"`
	Request musicBody `json:"request"`
}

const (
	musicPromptMax = 4100
	musicMinMS     = 3000
	musicMaxMS     = 300000
)

func (s *Service) checkPost(ctx context.Context, postID string) error {
	if postID == "" {
		return httpx.Fail(http.StatusBadRequest, "post_needed", "Pick the post this audio is for.")
	}
	if ps := s.svc().Posts; ps != nil {
		if _, err := ps.Get(ctx, postID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GenerateSFX(ctx context.Context, postID string, req contract.SFXRequest) (contract.Job, error) {
	if err := s.ready(ctx); err != nil {
		return contract.Job{}, err
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "text_needed", "Describe the sound you want.")
	}
	if req.DurationSeconds != 0 && (req.DurationSeconds < 0.5 || req.DurationSeconds > 30) {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "bad_duration", "A sound effect can be 0.5 to 30 seconds long. Leave the length empty to let ElevenLabs choose.")
	}
	if req.PromptInfluence < 0 || req.PromptInfluence > 1 {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "bad_influence", "Prompt influence must be between 0 and 1.")
	}
	if err := s.checkPost(ctx, postID); err != nil {
		return contract.Job{}, err
	}
	return s.svc().Jobs.Enqueue(ctx, KindSFX, sfxPayload{PostID: postID, Request: sfxBody(req)})
}

func (s *Service) GenerateMusic(ctx context.Context, postID string, req contract.MusicRequest) (contract.Job, error) {
	if err := s.ready(ctx); err != nil {
		return contract.Job{}, err
	}
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "prompt_needed", "Describe the music you want.")
	}
	if utf8.RuneCountInString(req.Prompt) > musicPromptMax {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "prompt_long", fmt.Sprintf("The music description can be at most %d characters.", musicPromptMax))
	}
	if req.LengthMS != 0 && (req.LengthMS < musicMinMS || req.LengthMS > musicMaxMS) {
		return contract.Job{}, httpx.Fail(http.StatusBadRequest, "bad_length", "Music can be 3 seconds to 5 minutes long.")
	}
	if err := s.checkPost(ctx, postID); err != nil {
		return contract.Job{}, err
	}
	sub, err := s.svc().Speech.Subscription(ctx)
	if err != nil {
		return contract.Job{}, err
	}
	if !sub.MusicAllowed {
		return contract.Job{}, httpx.Fail(http.StatusConflict, "music_not_allowed", "Your ElevenLabs plan does not include music. Music needs a paid plan.")
	}
	return s.svc().Jobs.Enqueue(ctx, KindMusic, musicPayload{PostID: postID, Request: musicBody(req)})
}

func (s *Service) storeAudio(ctx context.Context, take contract.Take, audio contract.Audio, prefix string, params any, spent []spend) (contract.Take, error) {
	ext := audio.Ext
	if ext == "" {
		ext = "mp3"
	}
	take.RequestID = audio.RequestID
	take.Credits = audio.Credits
	take.DurationMS = audio.DurationMS
	asset, err := s.svc().Media.ImportReader(ctx, bytes.NewReader(audio.Data), fmt.Sprintf("%s-%s.%s", prefix, take.ID, ext), "generated")
	if err != nil {
		take.Status, take.Error = "failed", "The audio was made but could not be saved. Try again."
		_, _ = s.saveTake(ctx, take, params, spent)
		return take, err
	}
	take.AssetID = asset.ID
	take.Status = "ready"
	return s.saveTake(ctx, take, params, spent)
}

func (s *Service) runSFX(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var p sfxPayload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil, err
	}
	model, err := s.setting(ctx, contract.SettingModelSFX)
	if err != nil {
		return nil, err
	}
	if model == "" {
		model = contract.DefaultModelSFX
	}
	take := contract.Take{ID: store.NewID(), Kind: "sfx", PostID: p.PostID, Prompt: p.Request.Text, ModelID: model, WindowMS: int64(p.Request.DurationSeconds * 1000)}
	report(0.1, "Making the sound.")
	audio, err := s.svc().Speech.SoundEffect(ctx, contract.SFXRequest(p.Request))
	if err != nil {
		take.Status, take.Error = "failed", failText(err)
		_, _ = s.saveTake(ctx, take, p.Request, nil)
		return nil, err
	}
	t, err := s.storeAudio(ctx, take, audio, "sfx", p.Request, []spend{{Kind: "sfx", Credits: audio.Credits, RequestID: audio.RequestID}})
	if err != nil {
		return nil, err
	}
	report(1, "The sound is ready.")
	return t, nil
}

func (s *Service) runMusic(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var p musicPayload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil, err
	}
	model, err := s.setting(ctx, contract.SettingModelMusic)
	if err != nil {
		return nil, err
	}
	if model == "" {
		model = contract.DefaultModelMusic
	}
	take := contract.Take{ID: store.NewID(), Kind: "music", PostID: p.PostID, Prompt: p.Request.Prompt, ModelID: model, WindowMS: p.Request.LengthMS}
	report(0.1, "Making the music. This can take a minute.")
	audio, err := s.svc().Speech.Music(ctx, contract.MusicRequest(p.Request))
	if err != nil {
		take.Status, take.Error = "failed", failText(err)
		_, _ = s.saveTake(ctx, take, p.Request, nil)
		return nil, err
	}
	t, err := s.storeAudio(ctx, take, audio, "music", p.Request, []spend{{Kind: "music", Credits: audio.Credits, RequestID: audio.RequestID}})
	if err != nil {
		return nil, err
	}
	report(1, "The music is ready.")
	return t, nil
}
