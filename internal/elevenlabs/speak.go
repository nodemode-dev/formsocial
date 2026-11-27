package elevenlabs

import (
	"context"
	"encoding/base64"
	"math"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const maxPreviousIDs = 3

type locator struct {
	ID      string `json:"pronunciation_dictionary_id"`
	Version string `json:"version_id,omitempty"`
}

type speakBody struct {
	Text          string                  `json:"text"`
	ModelID       string                  `json:"model_id"`
	VoiceSettings *contract.VoiceSettings `json:"voice_settings,omitempty"`
	Locators      []locator               `json:"pronunciation_dictionary_locators,omitempty"`
	Seed          *int                    `json:"seed,omitempty"`
	PreviousText  string                  `json:"previous_text,omitempty"`
	NextText      string                  `json:"next_text,omitempty"`
	PreviousIDs   []string                `json:"previous_request_ids,omitempty"`
	Normalization string                  `json:"apply_text_normalization"`
}

type alignmentBody struct {
	Characters []string  `json:"characters"`
	Starts     []float64 `json:"character_start_times_seconds"`
	Ends       []float64 `json:"character_end_times_seconds"`
}

type timestampsBody struct {
	AudioBase64 string         `json:"audio_base64"`
	Alignment   *alignmentBody `json:"alignment"`
}

func hasSettings(v contract.VoiceSettings) bool {
	return v.Stability != nil || v.SimilarityBoost != nil || v.Style != nil || v.Speed != nil || v.UseSpeakerBoost != nil
}

func (s *Service) Speak(ctx context.Context, req contract.SpeakRequest) (contract.Audio, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "empty_text", "There is no text to speak.")
	}
	voice := strings.TrimSpace(req.VoiceID)
	if voice == "" {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "no_voice", "Pick a voice first.")
	}
	format, err := pickFormat(req.OutputFormat, speechFormats)
	if err != nil {
		return contract.Audio{}, err
	}
	model := s.model(ctx, req.ModelID, contract.SettingModelSpeech, contract.DefaultModelSpeech)
	if m, ok := s.cachedModel(model); ok && m.MaxCharacters > 0 && utf8.RuneCountInString(req.Text) > m.MaxCharacters {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "text_too_long", "This text is too long for the chosen model. Split it into shorter parts.")
	}
	if req.Seed != nil && (*req.Seed < 0 || int64(*req.Seed) > 4294967295) {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "bad_seed", "The seed must be a whole number from 0 to 4294967295.")
	}
	body := speakBody{
		Text:          req.Text,
		ModelID:       model,
		Seed:          req.Seed,
		PreviousText:  req.PreviousText,
		NextText:      req.NextText,
		Normalization: "on",
	}
	if hasSettings(req.Settings) {
		vs := req.Settings
		if noSpeedModel(model) {
			vs.Speed, vs.Style, vs.UseSpeakerBoost = nil, nil, nil
		}
		if hasSettings(vs) {
			body.VoiceSettings = &vs
		}
	}
	if model != "eleven_v3" {
		ids := make([]string, 0, len(req.PreviousIDs))
		for _, id := range req.PreviousIDs {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) > maxPreviousIDs {
			ids = ids[len(ids)-maxPreviousIDs:]
		}
		body.PreviousIDs = ids
	}
	if loc, ok := s.dictionary(ctx); ok {
		body.Locators = []locator{{ID: loc.ID, Version: loc.Version}}
	}
	if _, err := s.sized(ctx); err != nil {
		return contract.Audio{}, err
	}
	release, err := s.limits.acquire(ctx, kindSpeech)
	if err != nil {
		return contract.Audio{}, err
	}
	defer release()
	q := url.Values{"output_format": {format}}
	rep, err := s.call(ctx, http.MethodPost, "/v1/text-to-speech/"+url.PathEscape(voice)+"/with-timestamps", q, body)
	if err != nil {
		return contract.Audio{}, err
	}
	var tb timestampsBody
	if err := decode(rep, &tb); err != nil {
		return contract.Audio{}, err
	}
	data, err := base64.StdEncoding.DecodeString(tb.AudioBase64)
	if err != nil {
		return contract.Audio{}, httpx.Fail(http.StatusBadGateway, "elevenlabs_bad_audio", "The audio from ElevenLabs could not be read. Try again.")
	}
	out := audioFor(format, data)
	out.RequestID = rep.requestID
	out.Alignment = toCharTimes(tb.Alignment)
	out.Credits = int64(utf8.RuneCountInString(req.Text))
	if rep.hasCost {
		out.Credits = rep.cost
	}
	if n := len(out.Alignment); n > 0 && strings.HasPrefix(format, "mp3_") {
		out.DurationMS = out.Alignment[n-1].EndMS
	}
	if out.DurationMS == 0 {
		out.DurationMS = measure(format, data)
	}
	return out, nil
}

func toCharTimes(a *alignmentBody) []contract.CharTime {
	if a == nil {
		return []contract.CharTime{}
	}
	n := len(a.Characters)
	if len(a.Starts) < n {
		n = len(a.Starts)
	}
	if len(a.Ends) < n {
		n = len(a.Ends)
	}
	out := make([]contract.CharTime, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, contract.CharTime{
			Char:    a.Characters[i],
			StartMS: int64(math.Round(a.Starts[i] * 1000)),
			EndMS:   int64(math.Round(a.Ends[i] * 1000)),
		})
	}
	return out
}

type sfxBody struct {
	Text            string   `json:"text"`
	ModelID         string   `json:"model_id"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	PromptInfluence *float64 `json:"prompt_influence,omitempty"`
	Loop            bool     `json:"loop"`
}

func (s *Service) SoundEffect(ctx context.Context, req contract.SFXRequest) (contract.Audio, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "empty_text", "Describe the sound effect first.")
	}
	if req.DurationSeconds != 0 && (req.DurationSeconds < 0.5 || req.DurationSeconds > 30) {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "bad_duration", "A sound effect must be from 0.5 to 30 seconds long.")
	}
	if req.PromptInfluence < 0 || req.PromptInfluence > 1 {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "bad_influence", "Prompt influence must be from 0 to 1.")
	}
	format, err := pickFormat(req.OutputFormat, speechFormats)
	if err != nil {
		return contract.Audio{}, err
	}
	if strings.HasPrefix(format, "wav_") && (req.Loop || format != "wav_48000") {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "bad_format", "Sound effects come as WAV only at 48 kHz and only when they do not loop. Use MP3 instead.")
	}
	body := sfxBody{
		Text:    req.Text,
		ModelID: s.model(ctx, "", contract.SettingModelSFX, contract.DefaultModelSFX),
		Loop:    req.Loop,
	}
	if req.DurationSeconds != 0 {
		d := req.DurationSeconds
		body.DurationSeconds = &d
	}
	if req.PromptInfluence != 0 {
		p := req.PromptInfluence
		body.PromptInfluence = &p
	}
	if _, err := s.sized(ctx); err != nil {
		return contract.Audio{}, err
	}
	release, err := s.limits.acquire(ctx, kindSFX)
	if err != nil {
		return contract.Audio{}, err
	}
	defer release()
	rep, err := s.call(ctx, http.MethodPost, "/v1/sound-generation", url.Values{"output_format": {format}}, body)
	if err != nil {
		return contract.Audio{}, err
	}
	out := audioFor(format, rep.body)
	out.RequestID = rep.requestID
	out.DurationMS = measure(format, rep.body)
	if rep.hasCost {
		out.Credits = rep.cost
	} else if req.DurationSeconds != 0 {
		out.Credits = int64(math.Ceil(req.DurationSeconds * 40))
	}
	return out, nil
}

type musicBody struct {
	Prompt       string `json:"prompt"`
	ModelID      string `json:"model_id"`
	LengthMS     *int64 `json:"music_length_ms,omitempty"`
	Instrumental bool   `json:"force_instrumental"`
}

func (s *Service) Music(ctx context.Context, req contract.MusicRequest) (contract.Audio, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "empty_prompt", "Describe the music first.")
	}
	if utf8.RuneCountInString(req.Prompt) > 4100 {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "prompt_too_long", "The music description is too long. Keep it under 4100 characters.")
	}
	if req.LengthMS != 0 && (req.LengthMS < 3000 || req.LengthMS > 300000) {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "bad_length", "Music must be from 3 seconds to 5 minutes long.")
	}
	if req.Seed != nil {
		return contract.Audio{}, httpx.Fail(http.StatusBadRequest, "seed_not_allowed", "ElevenLabs does not take a seed together with a music description. Remove the seed and try again.")
	}
	format, err := pickFormat(req.OutputFormat, musicFormats)
	if err != nil {
		return contract.Audio{}, err
	}
	allowed, err := s.sized(ctx)
	if err != nil {
		return contract.Audio{}, err
	}
	if !allowed {
		return contract.Audio{}, httpx.Fail(http.StatusForbidden, "music_needs_paid_plan", "Music needs a paid ElevenLabs plan. Upgrade the plan, then try again.")
	}
	body := musicBody{
		Prompt:       req.Prompt,
		ModelID:      s.model(ctx, "", contract.SettingModelMusic, contract.DefaultModelMusic),
		Instrumental: req.Instrumental,
	}
	if req.LengthMS != 0 {
		l := req.LengthMS
		body.LengthMS = &l
	}
	release, err := s.limits.acquire(ctx, kindMusic)
	if err != nil {
		return contract.Audio{}, err
	}
	defer release()
	rep, err := s.call(ctx, http.MethodPost, "/v1/music", url.Values{"output_format": {format}}, body)
	if err != nil {
		return contract.Audio{}, err
	}
	out := audioFor(format, rep.body)
	out.RequestID = rep.requestID
	out.DurationMS = measure(format, rep.body)
	if rep.hasCost {
		out.Credits = rep.cost
	}
	return out, nil
}
