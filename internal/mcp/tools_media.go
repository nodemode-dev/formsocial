package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const credits = " It spends ElevenLabs credits."

func takeProps() map[string]any {
	return map[string]any{
		"voice_id": str("ElevenLabs voice id; default is the script's voice, then the default voice in Settings"),
		"model_id": str("ElevenLabs model id; default is the script's model, then the default model"),
		"settings": obj("Voice settings; leave out for the voice's own", map[string]any{"stability": num("0 to 1"), "similarity_boost": num("0 to 1"),
			"style": num("0 to 1"), "speed": num("Speaking speed, 1 is normal"), "use_speaker_boost": boolp("Speaker boost")}),
		"fit":  boolp("Try to make the take fit the beat's time window"),
		"seed": intp("Seed, to make a take repeatable"),
	}
}

func init() { toolGroup(3, (*Service).registerMedia) }

func (s *Service) registerMedia() {
	beat := takeProps()
	beat["beat_id"] = str("Beat id")
	s.add(&Tool{Name: "voice_generate_beat", Title: "Voice one beat",
		Description: "Starts a job that speaks one beat's line with ElevenLabs and saves the audio as a new take. Returns the job; call job_wait, then takes_list to hear how it fits." + credits,
		Props:       beat, Required: []string{"beat_id"}, Handler: s.generateBeat})
	script := takeProps()
	script["script_id"] = str("Script id")
	s.add(&Tool{Name: "voice_generate_script", Title: "Voice a whole script",
		Description: "Starts a job that speaks every beat of a script, one new take per beat. Returns the job; call job_wait to see how it ends." + credits + " Check elevenlabs_status first.",
		Props:       script, Required: []string{"script_id"}, Handler: s.generateScript})
	s.add(&Tool{Name: "voice_generate_sfx", Title: "Make a sound effect",
		Description: "Starts a job that makes a sound effect for a post from a description and saves it as a take of kind sfx. Returns the job." + credits,
		Props: map[string]any{"post_id": str("Post id"), "text": str("What the sound is, in words"), "duration_seconds": num("Length in seconds; leave out to let ElevenLabs choose"),
			"prompt_influence": num("0 to 1: how closely to follow the words"), "loop": boolp("Make it loop cleanly")},
		Required: []string{"post_id", "text"}, Handler: s.generateSFX})
	s.add(&Tool{Name: "voice_generate_music", Title: "Make music",
		Description: "Starts a job that makes a music bed for a post from a description and saves it as a take of kind music. Returns the job." + credits,
		Props: map[string]any{"post_id": str("Post id"), "prompt": str("The music, in words"), "length_ms": intp("Length in milliseconds"),
			"instrumental": boolp("No singing"), "seed": intp("Seed, to make it repeatable")},
		Required: []string{"post_id", "prompt"}, Handler: s.generateMusic})
	s.add(&Tool{Name: "take_choose", Title: "Choose a take", Idempotent: true,
		Description: "Makes a take the chosen one: for a voice take, the one its beat uses in the mix.",
		Props:       map[string]any{"take_id": str("Take id")}, Required: []string{"take_id"}, Handler: s.takeChoose})
	s.add(&Tool{Name: "take_reject", Title: "Reject a take", Idempotent: true,
		Description: "Marks a take as rejected so it is not used. The audio is kept.",
		Props:       map[string]any{"take_id": str("Take id")}, Required: []string{"take_id"}, Handler: s.takeReject})
	layer := obj("A layer", map[string]any{"take_id": str("Take id"), "kind": enum("Layer kind", "voice", "sfx", "music"), "start_ms": intp("Start in the video, milliseconds"),
		"gain_db": num("Gain in dB"), "fade_in_ms": intp("Fade in, milliseconds"), "fade_out_ms": intp("Fade out, milliseconds"),
		"duck": boolp("Lower this layer while a voice speaks"), "loop": boolp("Repeat to the end of the video")}, "take_id")
	s.add(&Tool{Name: "mix_save", Title: "Save the mix",
		Description: "Changes a post's audio mix. Send the rev from mix_get; fields you leave out stay as they are, and layers, if given, replaces every layer. Returns the mix with its new rev.",
		Props: map[string]any{"post_id": str("Post id"), "rev": intp("The rev you last read"), "script_id": str("Script whose chosen takes are the voice"),
			"layers": list("Every layer", layer), "duck_db": num("How far ducked layers drop, dB"), "target_lufs": num("Loudness target, LUFS"), "peak_db": num("Highest peak, dBTP")},
		Required: []string{"post_id", "rev"}, Handler: s.mixSave})
	s.add(&Tool{Name: "render_post", Title: "Render a post",
		Description: "Starts one job per video clip of the post that puts the mix onto it. Returns the jobs; call job_wait on each, then renders_list.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.renderPost})
	s.add(&Tool{Name: "render_asset", Title: "Render one video",
		Description: "Starts a job that puts the post's mix onto one source video. Returns the job.",
		Props:       map[string]any{"post_id": str("Post id"), "source_asset_id": str("Video asset id")}, Required: []string{"post_id", "source_asset_id"}, Handler: s.renderAsset})
	s.add(&Tool{Name: "fmc_export", Title: "Export for FormCut",
		Description: "Writes a FormCut project file for one of the post's videos with its audio layers, so a person can fine-tune the edit in FormCut. Returns the file's path on the server.",
		Props:       map[string]any{"post_id": str("Post id"), "source_asset_id": str("Video asset id")}, Required: []string{"post_id", "source_asset_id"}, Handler: s.fmcExport})
	s.add(&Tool{Name: "import_vo_scripts", Title: "Import voice-over scripts", Owner: true, Idempotent: true,
		Description: "Reads a voice-over scripts Markdown file on the server and adds or updates its apps, posts, scripts and beats. Owner only. Returns what was added and what was skipped.",
		Props:       map[string]any{"path": str("Path of the Markdown file on the server")}, Required: []string{"path"}, Handler: s.importer3("vo")})
	s.add(&Tool{Name: "import_social_folder", Title: "Import a social folder", Owner: true, Idempotent: true,
		Description: "Reads a folder of social post media on the server into the library and attaches the videos to their posts. Owner only. Returns what was added and what was skipped.",
		Props:       map[string]any{"path": str("Path of the folder on the server")}, Required: []string{"path"}, Handler: s.importer3("folder")})
	s.add(&Tool{Name: "import_post_kit", Title: "Import a post kit", Owner: true, Idempotent: true,
		Description: "Reads a post kit HTML file on the server and adds or updates its posts and platform texts. Owner only. Returns what was added and what was skipped.",
		Props:       map[string]any{"path": str("Path of the HTML file on the server")}, Required: []string{"path"}, Handler: s.importer3("kit")})
}

type takeIn struct {
	BeatID   string                  `json:"beat_id"`
	ScriptID string                  `json:"script_id"`
	VoiceID  string                  `json:"voice_id"`
	ModelID  string                  `json:"model_id"`
	Settings *contract.VoiceSettings `json:"settings"`
	Fit      bool                    `json:"fit"`
	Seed     *int                    `json:"seed"`
}

func (t takeIn) options() contract.TakeOptions {
	return contract.TakeOptions{VoiceID: t.VoiceID, ModelID: t.ModelID, Settings: t.Settings, Fit: t.Fit, Seed: t.Seed}
}

func (s *Service) generate(ctx context.Context, raw json.RawMessage, script bool) (any, string, error) {
	var in takeIn
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	var j contract.Job
	if script {
		if in.BeatID != "" {
			return nil, "", fail("this tool takes script_id; use voice_generate_beat for one beat")
		}
		if err := need("the script id", in.ScriptID); err != nil {
			return nil, "", err
		}
		j, err = svc.GenerateScript(ctx, in.ScriptID, in.options())
	} else {
		if in.ScriptID != "" {
			return nil, "", fail("this tool takes beat_id; use voice_generate_script for a whole script")
		}
		if err := need("the beat id", in.BeatID); err != nil {
			return nil, "", err
		}
		j, err = svc.GenerateBeat(ctx, in.BeatID, in.options())
	}
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"job": j}, jobLine(j), nil
}

func (s *Service) generateBeat(ctx context.Context, raw json.RawMessage) (any, string, error) {
	return s.generate(ctx, raw, false)
}

func (s *Service) generateScript(ctx context.Context, raw json.RawMessage) (any, string, error) {
	return s.generate(ctx, raw, true)
}

func (s *Service) generateSFX(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID          string  `json:"post_id"`
		Text            string  `json:"text"`
		DurationSeconds float64 `json:"duration_seconds"`
		PromptInfluence float64 `json:"prompt_influence"`
		Loop            bool    `json:"loop"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("a description of the sound", in.Text); err != nil {
		return nil, "", err
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	j, err := svc.GenerateSFX(ctx, in.PostID, contract.SFXRequest{Text: in.Text, DurationSeconds: in.DurationSeconds, PromptInfluence: in.PromptInfluence, Loop: in.Loop})
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"job": j}, jobLine(j), nil
}

func (s *Service) generateMusic(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID       string `json:"post_id"`
		Prompt       string `json:"prompt"`
		LengthMS     int64  `json:"length_ms"`
		Instrumental bool   `json:"instrumental"`
		Seed         *int   `json:"seed"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("a description of the music", in.Prompt); err != nil {
		return nil, "", err
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	j, err := svc.GenerateMusic(ctx, in.PostID, contract.MusicRequest{Prompt: in.Prompt, LengthMS: in.LengthMS, Instrumental: in.Instrumental, Seed: in.Seed})
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"job": j}, jobLine(j), nil
}

func (s *Service) takeMark(ctx context.Context, raw json.RawMessage, choose bool) (any, string, error) {
	var in struct {
		TakeID string `json:"take_id"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the take id", in.TakeID); err != nil {
		return nil, "", err
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	if choose {
		err = svc.Choose(ctx, in.TakeID)
	} else {
		err = svc.Reject(ctx, in.TakeID)
	}
	if err != nil {
		return nil, "", err
	}
	t, err := svc.Take(ctx, in.TakeID)
	if err != nil {
		return nil, "", err
	}
	return t, "The take is now " + t.Status + ".", nil
}

func (s *Service) takeChoose(ctx context.Context, raw json.RawMessage) (any, string, error) {
	return s.takeMark(ctx, raw, true)
}

func (s *Service) takeReject(ctx context.Context, raw json.RawMessage) (any, string, error) {
	return s.takeMark(ctx, raw, false)
}

func (s *Service) mixSave(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID     string               `json:"post_id"`
		Rev        int                  `json:"rev"`
		ScriptID   *string              `json:"script_id"`
		Layers     *[]contract.MixLayer `json:"layers"`
		DuckDB     *float64             `json:"duck_db"`
		TargetLUFS *float64             `json:"target_lufs"`
		PeakDB     *float64             `json:"peak_db"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	m, err := svc.Mix(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	m.PostID, m.Rev = in.PostID, in.Rev
	set(&m.ScriptID, in.ScriptID)
	set(&m.Layers, in.Layers)
	set(&m.DuckDB, in.DuckDB)
	set(&m.TargetLUFS, in.TargetLUFS)
	set(&m.PeakDB, in.PeakDB)
	out, err := svc.SaveMix(ctx, m)
	if err != nil {
		return nil, "", err
	}
	out.Layers = orEmpty(out.Layers)
	return out, fmt.Sprintf("Saved the mix with %s; its rev is now %d.", plural(len(out.Layers), "layer", "layers"), out.Rev), nil
}
