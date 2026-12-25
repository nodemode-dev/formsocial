package contract

import (
	"context"
	"io"
	"net/http"
)

const (
	RoutePosts    = "/api/posts"
	RouteMedia    = "/api/media"
	RouteScripts  = "/api/scripts"
	RouteImport   = "/api/import"
	RouteSpeech   = "/api/elevenlabs"
	RouteVoice    = "/api/voice"
	RouteRender   = "/api/render"
	RouteAccounts = "/api/accounts"
	RouteSettings = "/api/settings"
	RouteReview   = "/api/review"
	RouteAgents   = "/api/agents"
	RouteDock     = "/api/dock"
	RouteMCP      = "/mcp"
	RouteJobs     = "/api/jobs"
	RouteEvents   = "/api/events"
	RouteAuth     = "/api/auth"
)

const (
	SecretElevenLabsKey = "elevenlabs.api_key"
	SettingVoiceDefault = "voice.default_id"
	SettingModelSpeech  = "elevenlabs.model.speech"
	SettingModelSFX     = "elevenlabs.model.sfx"
	SettingModelMusic   = "elevenlabs.model.music"
	SettingDictionary   = "elevenlabs.dictionary"
	SettingOutsideAgent = "mcp.outside_agents"
)

const (
	DefaultModelSpeech = "eleven_multilingual_v2"
	DefaultModelSFX    = "eleven_text_to_sound_v3"
	DefaultModelMusic  = "music_v2_5"
)

const (
	TopicJob    = "job"
	TopicPost   = "post"
	TopicTake   = "take"
	TopicRender = "render"
	TopicReview = "review"
	TopicAsset  = "asset"
)

type Principal struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Via    string `json:"via"`
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey{}).(*Principal)
	return p
}

type App struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Spoken   string `json:"spoken"`
	Position int    `json:"position"`
}

type Post struct {
	ID        string    `json:"id"`
	AppID     string    `json:"app_id"`
	Series    string    `json:"series"`
	Title     string    `json:"title"`
	Caption   string    `json:"caption"`
	Status    string    `json:"status"`
	PublishAt int64     `json:"publish_at"`
	Rev       int       `json:"rev"`
	CreatedBy string    `json:"created_by"`
	CreatedAt int64     `json:"created_at"`
	UpdatedAt int64     `json:"updated_at"`
	Variants  []Variant `json:"variants,omitempty"`
	Assets    []Asset   `json:"assets,omitempty"`
}

type PostPatch struct {
	Rev       int     `json:"rev"`
	AppID     *string `json:"app_id,omitempty"`
	Series    *string `json:"series,omitempty"`
	Title     *string `json:"title,omitempty"`
	Caption   *string `json:"caption,omitempty"`
	PublishAt *int64  `json:"publish_at,omitempty"`
}

type PostFilter struct {
	Status string
	AppID  string
	Series string
	Query  string
	Limit  int
	After  string
}

type Variant struct {
	ID          string `json:"id"`
	PostID      string `json:"post_id"`
	Platform    string `json:"platform"`
	Label       string `json:"label"`
	Body        string `json:"body"`
	Link        string `json:"link"`
	AssetID     string `json:"asset_id"`
	Status      string `json:"status"`
	RemoteID    string `json:"remote_id"`
	RemoteURL   string `json:"remote_url"`
	PublishedAt int64  `json:"published_at"`
	Position    int    `json:"position"`
	Rev         int    `json:"rev"`
	UpdatedAt   int64  `json:"updated_at"`
	Count       int    `json:"count"`
	Limit       int    `json:"limit"`
}

type PlatformSpec struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	TextLimit int      `json:"text_limit"`
	LinkCost  int      `json:"link_cost"`
	Aspects   []string `json:"aspects"`
	Handle    string   `json:"handle"`
	URL       string   `json:"url"`
	Posting   string   `json:"posting"`
}

type Asset struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Name       string  `json:"name"`
	Mime       string  `json:"mime"`
	Bytes      int64   `json:"bytes"`
	SHA256     string  `json:"sha256"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Aspect     string  `json:"aspect"`
	DurationMS int64   `json:"duration_ms"`
	FPS        float64 `json:"fps"`
	VCodec     string  `json:"vcodec"`
	ACodec     string  `json:"acodec"`
	HasAudio   bool    `json:"has_audio"`
	Source     string  `json:"source"`
	CreatedAt  int64   `json:"created_at"`
	Role       string  `json:"role,omitempty"`
}

type Script struct {
	ID       string `json:"id"`
	PostID   string `json:"post_id"`
	Seq      int    `json:"seq"`
	Number   string `json:"number"`
	Title    string `json:"title"`
	LengthMS int64  `json:"length_ms"`
	FullRead string `json:"full_read"`
	VoiceID  string `json:"voice_id"`
	ModelID  string `json:"model_id"`
	Status   string `json:"status"`
	Rev      int    `json:"rev"`
	Beats    []Beat `json:"beats"`
}

type Beat struct {
	ID       string `json:"id"`
	ScriptID string `json:"script_id"`
	Position int    `json:"position"`
	StartMS  int64  `json:"start_ms"`
	EndMS    int64  `json:"end_ms"`
	OnScreen string `json:"on_screen"`
	Line     string `json:"line"`
	TakeID   string `json:"take_id"`
}

type VoiceSettings struct {
	Stability       *float64 `json:"stability,omitempty"`
	SimilarityBoost *float64 `json:"similarity_boost,omitempty"`
	Style           *float64 `json:"style,omitempty"`
	Speed           *float64 `json:"speed,omitempty"`
	UseSpeakerBoost *bool    `json:"use_speaker_boost,omitempty"`
}

type Voice struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Category   string            `json:"category"`
	Labels     map[string]string `json:"labels"`
	PreviewURL string            `json:"preview_url"`
	Settings   VoiceSettings     `json:"settings"`
	Favourite  bool              `json:"favourite"`
}

type Model struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	MaxCharacters int    `json:"max_characters"`
	CanSpeak      bool   `json:"can_speak"`
	CanSetSpeed   bool   `json:"can_set_speed"`
}

type Subscription struct {
	Tier           string `json:"tier"`
	Status         string `json:"status"`
	CreditsUsed    int64  `json:"credits_used"`
	CreditsLimit   int64  `json:"credits_limit"`
	CreditsLeft    int64  `json:"credits_left"`
	ResetsAt       int64  `json:"resets_at"`
	SpeechParallel int    `json:"speech_parallel"`
	MusicParallel  int    `json:"music_parallel"`
	SFXParallel    int    `json:"sfx_parallel"`
	MusicAllowed   bool   `json:"music_allowed"`
}

type CharTime struct {
	Char    string `json:"c"`
	StartMS int64  `json:"s"`
	EndMS   int64  `json:"e"`
}

type SpeakRequest struct {
	Text         string
	VoiceID      string
	ModelID      string
	Settings     VoiceSettings
	Seed         *int
	PreviousText string
	NextText     string
	PreviousIDs  []string
	OutputFormat string
}

type Audio struct {
	Data       []byte
	Mime       string
	Ext        string
	DurationMS int64
	Alignment  []CharTime
	RequestID  string
	Credits    int64
}

type SFXRequest struct {
	Text            string
	DurationSeconds float64
	PromptInfluence float64
	Loop            bool
	OutputFormat    string
}

type MusicRequest struct {
	Prompt       string
	LengthMS     int64
	Instrumental bool
	Seed         *int
	OutputFormat string
}

type DictionaryRule struct {
	Find          string `json:"find"`
	Say           string `json:"say"`
	CaseSensitive bool   `json:"case_sensitive"`
}

type Take struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	ScriptID   string     `json:"script_id"`
	BeatID     string     `json:"beat_id"`
	PostID     string     `json:"post_id"`
	AssetID    string     `json:"asset_id"`
	Prompt     string     `json:"prompt"`
	VoiceID    string     `json:"voice_id"`
	ModelID    string     `json:"model_id"`
	Alignment  []CharTime `json:"alignment,omitempty"`
	DurationMS int64      `json:"duration_ms"`
	WindowMS   int64      `json:"window_ms"`
	OverrunMS  int64      `json:"overrun_ms"`
	RequestID  string     `json:"request_id"`
	Credits    int64      `json:"cost_credits"`
	Status     string     `json:"status"`
	Error      string     `json:"error"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  int64      `json:"created_at"`
}

type TakeOptions struct {
	VoiceID  string         `json:"voice_id"`
	ModelID  string         `json:"model_id"`
	Settings *VoiceSettings `json:"settings,omitempty"`
	Fit      bool           `json:"fit"`
	Seed     *int           `json:"seed,omitempty"`
}

type MixLayer struct {
	TakeID  string  `json:"take_id"`
	Kind    string  `json:"kind"`
	StartMS int64   `json:"start_ms"`
	GainDB  float64 `json:"gain_db"`
	FadeIn  int64   `json:"fade_in_ms"`
	FadeOut int64   `json:"fade_out_ms"`
	Duck    bool    `json:"duck"`
	Loop    bool    `json:"loop"`
}

type Mix struct {
	ID         string     `json:"id"`
	PostID     string     `json:"post_id"`
	ScriptID   string     `json:"script_id"`
	Layers     []MixLayer `json:"layers"`
	DuckDB     float64    `json:"duck_db"`
	TargetLUFS float64    `json:"target_lufs"`
	PeakDB     float64    `json:"peak_db"`
	Rev        int        `json:"rev"`
}

type Render struct {
	ID            string `json:"id"`
	PostID        string `json:"post_id"`
	MixID         string `json:"mix_id"`
	SourceAssetID string `json:"source_asset_id"`
	OutputAssetID string `json:"output_asset_id"`
	Status        string `json:"status"`
	Error         string `json:"error"`
	JobID         string `json:"job_id"`
	CreatedAt     int64  `json:"created_at"`
	FinishedAt    int64  `json:"finished_at"`
}

type Review struct {
	ID          string `json:"id"`
	PostID      string `json:"post_id"`
	RequestedBy string `json:"requested_by"`
	ReviewerID  string `json:"reviewer_id"`
	State       string `json:"state"`
	Note        string `json:"note"`
	CreatedAt   int64  `json:"created_at"`
	DecidedAt   int64  `json:"decided_at"`
}

type Comment struct {
	ID         string `json:"id"`
	PostID     string `json:"post_id"`
	TargetKind string `json:"target_kind"`
	TargetID   string `json:"target_id"`
	ParentID   string `json:"parent_id"`
	AuthorID   string `json:"author_id"`
	Body       string `json:"body"`
	Resolved   bool   `json:"resolved"`
	CreatedAt  int64  `json:"created_at"`
}

type Account struct {
	ID        string            `json:"id"`
	Platform  string            `json:"platform"`
	Handle    string            `json:"handle"`
	Label     string            `json:"label"`
	Meta      map[string]string `json:"meta"`
	State     string            `json:"state"`
	CheckedAt int64             `json:"checked_at"`
}

type Job struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Payload    string  `json:"payload"`
	Status     string  `json:"status"`
	Progress   float64 `json:"progress"`
	Note       string  `json:"note"`
	Result     string  `json:"result"`
	Error      string  `json:"error"`
	CreatedBy  string  `json:"created_by"`
	CreatedAt  int64   `json:"created_at"`
	StartedAt  int64   `json:"started_at"`
	FinishedAt int64   `json:"finished_at"`
}

type ImportReport struct {
	Apps     int      `json:"apps"`
	Posts    int      `json:"posts"`
	Variants int      `json:"variants"`
	Assets   int      `json:"assets"`
	Scripts  int      `json:"scripts"`
	Beats    int      `json:"beats"`
	Skipped  []string `json:"skipped"`
	Warnings []string `json:"warnings"`
}

type JobHandler func(ctx context.Context, job Job, report func(progress float64, note string)) (result any, err error)

type Auth interface {
	Require(next http.Handler) http.Handler
	RequireOwner(next http.Handler) http.Handler
	Optional(next http.Handler) http.Handler
	IssueTabToken(ctx context.Context, userID, label string) (token string, revoke func(), err error)
	Resolve(ctx context.Context, bearer string) (*Principal, error)
}

type Secrets interface {
	Put(ctx context.Context, name, value string) error
	Get(ctx context.Context, name string) (value string, found bool, err error)
	Known(ctx context.Context, name string) (found bool, last4 string, err error)
	Delete(ctx context.Context, name string) error
}

type Jobs interface {
	Register(kind string, parallel int, handler JobHandler)
	Enqueue(ctx context.Context, kind string, payload any) (Job, error)
	Get(ctx context.Context, id string) (Job, error)
	Cancel(ctx context.Context, id string) error
}

type Events interface {
	Publish(topic string, data any)
}

type Settings interface {
	Get(ctx context.Context, name string) (string, error)
	Set(ctx context.Context, name, value string) error
}

type Accounts interface {
	List(ctx context.Context) ([]Account, error)
	Get(ctx context.Context, id string) (Account, error)
	Credential(ctx context.Context, id string) (map[string]string, error)
	SetCredential(ctx context.Context, id string, credential map[string]string) error
	SetState(ctx context.Context, id, state string) (Account, error)
	ForPlatform(ctx context.Context, platform string) ([]Account, error)
	Platforms() []PlatformSpec
}

type Posts interface {
	Apps(ctx context.Context) ([]App, error)
	UpsertApp(ctx context.Context, a App) error
	List(ctx context.Context, f PostFilter) ([]Post, error)
	Get(ctx context.Context, id string) (Post, error)
	Create(ctx context.Context, p Post) (Post, error)
	Update(ctx context.Context, id string, patch PostPatch) (Post, error)
	SetStatus(ctx context.Context, id, status string) (Post, error)
	Delete(ctx context.Context, id string) error
	SaveVariant(ctx context.Context, v Variant) (Variant, error)
	DeleteVariant(ctx context.Context, id string) error
	AttachAsset(ctx context.Context, postID, assetID, role string, position int) error
	DetachAsset(ctx context.Context, postID, assetID string) error
	ReviewAgain(ctx context.Context, postID string) error
	Measure(platform, body, link string) (count, limit int)
}

type Media interface {
	ImportFile(ctx context.Context, path, name, source string) (Asset, error)
	ImportReader(ctx context.Context, r io.Reader, name, source string) (Asset, error)
	Get(ctx context.Context, id string) (Asset, error)
	FindByName(ctx context.Context, name string) (Asset, bool, error)
	List(ctx context.Context, kind string, limit int, after string) ([]Asset, error)
	Path(ctx context.Context, id string) (string, error)
	Delete(ctx context.Context, id string) error
}

type Scripts interface {
	Get(ctx context.Context, id string) (Script, error)
	ForPost(ctx context.Context, postID string) ([]Script, error)
	List(ctx context.Context) ([]Script, error)
	Save(ctx context.Context, s Script) (Script, error)
	SaveBeat(ctx context.Context, b Beat) (Beat, error)
	Beat(ctx context.Context, id string) (Beat, error)
	SetBeatTake(ctx context.Context, beatID, takeID string) error
	SetStatus(ctx context.Context, id, status string) error
	Delete(ctx context.Context, id string) error
}

type Importer interface {
	VOScripts(ctx context.Context, markdownPath string) (ImportReport, error)
	SocialFolder(ctx context.Context, dir string) (ImportReport, error)
	PostKit(ctx context.Context, htmlPath string) (ImportReport, error)
}

type Speech interface {
	Configured(ctx context.Context) bool
	Subscription(ctx context.Context) (Subscription, error)
	Voices(ctx context.Context, refresh bool) ([]Voice, error)
	Models(ctx context.Context) ([]Model, error)
	Speak(ctx context.Context, req SpeakRequest) (Audio, error)
	SoundEffect(ctx context.Context, req SFXRequest) (Audio, error)
	Music(ctx context.Context, req MusicRequest) (Audio, error)
	SyncDictionary(ctx context.Context, rules []DictionaryRule) error
}

type VoiceWork interface {
	GenerateBeat(ctx context.Context, beatID string, opt TakeOptions) (Job, error)
	GenerateScript(ctx context.Context, scriptID string, opt TakeOptions) (Job, error)
	GenerateSFX(ctx context.Context, postID string, req SFXRequest) (Job, error)
	GenerateMusic(ctx context.Context, postID string, req MusicRequest) (Job, error)
	Takes(ctx context.Context, scriptID, postID, kind string) ([]Take, error)
	Take(ctx context.Context, id string) (Take, error)
	Choose(ctx context.Context, takeID string) error
	Reject(ctx context.Context, takeID string) error
	Dictionary(ctx context.Context) ([]DictionaryRule, error)
	SetDictionary(ctx context.Context, rules []DictionaryRule) error
}

type Rendering interface {
	Mix(ctx context.Context, postID string) (Mix, error)
	SaveMix(ctx context.Context, m Mix) (Mix, error)
	RenderPost(ctx context.Context, postID string) ([]Job, error)
	RenderAsset(ctx context.Context, postID, sourceAssetID string) (Job, error)
	Renders(ctx context.Context, postID string) ([]Render, error)
	ExportFMC(ctx context.Context, postID, sourceAssetID string) (path string, err error)
	Tooling(ctx context.Context) (ffmpeg, ffprobe string, err error)
}

type Reviews interface {
	Request(ctx context.Context, postID, reviewerID, note string) (Review, error)
	Decide(ctx context.Context, reviewID, state, note string) (Review, error)
	ForPost(ctx context.Context, postID string) ([]Review, error)
	Queue(ctx context.Context, reviewerID string) ([]Review, error)
	Comment(ctx context.Context, c Comment) (Comment, error)
	Comments(ctx context.Context, postID string) ([]Comment, error)
	Resolve(ctx context.Context, commentID string, resolved bool) error
	ExportMarkdown(ctx context.Context, w io.Writer, postIDs []string) error
}

type Services struct {
	Auth      Auth
	Secrets   Secrets
	Jobs      Jobs
	Events    Events
	Settings  Settings
	Accounts  Accounts
	Posts     Posts
	Media     Media
	Scripts   Scripts
	Importer  Importer
	Speech    Speech
	Voice     VoiceWork
	Rendering Rendering
	Reviews   Reviews
	Publish   Publishing
	Links     Links
	Hooks     Hooks
	Recipes   Recipes
}
