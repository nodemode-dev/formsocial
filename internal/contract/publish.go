package contract

import (
	"context"
	"net/http"
)

const (
	RoutePublish     = "/api/publish"
	RouteRecipes     = "/api/recipes"
	RouteHooks       = "/api/hooks"
	RouteHookIn      = "/hooks/in"
	RoutePublicMedia = "/public/media"
	RouteOAuth       = "/api/oauth"
)

const (
	TopicPublication = "publication"
	TopicRun         = "run"
	TopicHook        = "hook"
)

const (
	EventPostCreated        = "post.created"
	EventPostStatus         = "post.status"
	EventReviewRequested    = "review.requested"
	EventReviewDecided      = "review.decided"
	EventRenderReady        = "render.ready"
	EventPublicationDone    = "publication.done"
	EventPublicationFailed  = "publication.failed"
	EventRunFinished        = "run.finished"
	EventHookReceived       = "hook.received"
	TriggerPostApproved     = "post.approved"
	TriggerPublishTime      = "publish.time"
	TriggerHookReceived     = "hook.received"
	TriggerManual           = "manual"
	TriggerReviewRequested  = "review.requested"
	PublicationPublished    = "published"
	PublicationPending      = "pending"
	PublicationHandoff      = "handoff"
	PublicationFailed       = "failed"
	SettingPublishDryRun    = "publish.dry_run"
	SettingSchedulerEnabled = "recipes.scheduler"
	MayHavePosted           = "The post may have gone out: check the account before publishing again."
)

type CredentialField struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Help   string `json:"help"`
	Secret bool   `json:"secret"`
	Filled string `json:"filled_by"`
}

type ConnectorInfo struct {
	Platform    string            `json:"platform"`
	Name        string            `json:"name"`
	Mode        string            `json:"mode"`
	Aspects     []string          `json:"aspects"`
	Media       []string          `json:"media"`
	NeedsMedia  bool              `json:"needs_media"`
	NeedsPublic bool              `json:"needs_public_url"`
	OAuth       bool              `json:"oauth"`
	Fields      []CredentialField `json:"fields"`
	Setup       string            `json:"setup"`
	Unverified  []string          `json:"unverified"`
}

type PublishRequest struct {
	Post       Post
	Variant    Variant
	Account    Account
	Credential map[string]string
	Asset      *Asset
	AssetPath  string
	PublicLink func(ctx context.Context, ttlSeconds int) (string, error)
	DryRun     bool
	HTTP       *http.Client
}

type PublishResult struct {
	State      string            `json:"state"`
	RemoteID   string            `json:"remote_id"`
	RemoteURL  string            `json:"remote_url"`
	Note       string            `json:"note"`
	Credential map[string]string `json:"-"`
	Handoff    *Handoff          `json:"handoff,omitempty"`
}

type Handoff struct {
	OpenURL  string `json:"open_url"`
	CopyText string `json:"copy_text"`
	AssetID  string `json:"asset_id"`
	Steps    string `json:"steps"`
}

type Connector interface {
	Info() ConnectorInfo
	Check(ctx context.Context, account Account, credential map[string]string, client *http.Client) (handle string, updated map[string]string, err error)
	Publish(ctx context.Context, req PublishRequest) (PublishResult, error)
}

type OAuthConnector interface {
	Connector
	AuthURL(credential map[string]string, redirectURI, state, verifier string) (string, error)
	Exchange(ctx context.Context, credential map[string]string, redirectURI, code, verifier string, client *http.Client) (map[string]string, error)
}

type Publication struct {
	ID         string   `json:"id"`
	PostID     string   `json:"post_id"`
	VariantID  string   `json:"variant_id"`
	AccountID  string   `json:"account_id"`
	Platform   string   `json:"platform"`
	AssetID    string   `json:"asset_id"`
	State      string   `json:"state"`
	RemoteID   string   `json:"remote_id"`
	RemoteURL  string   `json:"remote_url"`
	Note       string   `json:"note"`
	Error      string   `json:"error"`
	DryRun     bool     `json:"dry_run"`
	Handoff    *Handoff `json:"handoff,omitempty"`
	JobID      string   `json:"job_id"`
	RunID      string   `json:"run_id"`
	CreatedBy  string   `json:"created_by"`
	CreatedAt  int64    `json:"created_at"`
	FinishedAt int64    `json:"finished_at"`
}

type PublishOptions struct {
	AccountID string `json:"account_id"`
	AssetID   string `json:"asset_id"`
	DryRun    bool   `json:"dry_run"`
	RunID     string `json:"run_id"`
}

type Publishing interface {
	Register(c Connector)
	Connectors() []ConnectorInfo
	Connector(platform string) (Connector, bool)
	PublishVariant(ctx context.Context, variantID string, opt PublishOptions) (Job, error)
	PublishPost(ctx context.Context, postID string, opt PublishOptions) ([]Job, error)
	Publications(ctx context.Context, postID string) ([]Publication, error)
	Publication(ctx context.Context, id string) (Publication, error)
	CheckAccount(ctx context.Context, accountID string) (Account, error)
	PickAsset(ctx context.Context, post Post, platform string) (*Asset, error)
}

type Links interface {
	Create(ctx context.Context, assetID string, ttlSeconds int) (url string, err error)
	Available() bool
}

type HookOut struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	URL       string   `json:"url"`
	Events    []string `json:"events"`
	Enabled   bool     `json:"enabled"`
	Failures  int      `json:"failures"`
	SecretSet bool     `json:"secret_set"`
	CreatedAt int64    `json:"created_at"`
}

type HookIn struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Enabled    bool   `json:"enabled"`
	SecretSet  bool   `json:"secret_set"`
	URL        string `json:"url"`
	LastSeenAt int64  `json:"last_seen_at"`
	CreatedAt  int64  `json:"created_at"`
}

type HookDelivery struct {
	ID         string `json:"id"`
	HookID     string `json:"hook_id"`
	Direction  string `json:"direction"`
	Event      string `json:"event"`
	State      string `json:"state"`
	Attempts   int    `json:"attempts"`
	StatusCode int    `json:"status_code"`
	Error      string `json:"error"`
	Payload    string `json:"payload"`
	CreatedAt  int64  `json:"created_at"`
	NextAt     int64  `json:"next_at"`
}

type Hooks interface {
	Emit(ctx context.Context, event string, data any)
	Send(ctx context.Context, hookID, event string, data any) (HookDelivery, error)
	Outbound(ctx context.Context) ([]HookOut, error)
	Inbound(ctx context.Context) ([]HookIn, error)
	OnReceive(fn func(ctx context.Context, hook HookIn, event string, payload []byte))
}

type RecipeStep struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Name   string            `json:"name"`
	With   map[string]string `json:"with"`
	Needs  []string          `json:"needs"`
	OnFail string            `json:"on_fail"`
}

type RecipeGraph struct {
	Trigger map[string]string `json:"trigger"`
	If      map[string]string `json:"if"`
	Steps   []RecipeStep      `json:"steps"`
}

type Recipe struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	TriggerKind string      `json:"trigger_kind"`
	Graph       RecipeGraph `json:"graph"`
	Enabled     bool        `json:"enabled"`
	Builtin     bool        `json:"builtin"`
	Rev         int         `json:"rev"`
	UpdatedAt   int64       `json:"updated_at"`
}

type RunStep struct {
	ID         string `json:"id"`
	RunID      string `json:"run_id"`
	Position   int    `json:"position"`
	StepID     string `json:"step_id"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	Input      string `json:"input"`
	Output     string `json:"output"`
	Error      string `json:"error"`
	Attempts   int    `json:"attempts"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
}

type Run struct {
	ID         string    `json:"id"`
	RecipeID   string    `json:"recipe_id"`
	PostID     string    `json:"post_id"`
	Trigger    string    `json:"trigger"`
	Status     string    `json:"status"`
	StartedAt  int64     `json:"started_at"`
	FinishedAt int64     `json:"finished_at"`
	Steps      []RunStep `json:"steps,omitempty"`
}

type StepKind struct {
	Kind   string            `json:"kind"`
	Title  string            `json:"title"`
	Help   string            `json:"help"`
	Fields []CredentialField `json:"fields"`
}

type Recipes interface {
	List(ctx context.Context) ([]Recipe, error)
	Get(ctx context.Context, id string) (Recipe, error)
	Save(ctx context.Context, r Recipe) (Recipe, error)
	Fire(ctx context.Context, trigger string, postID string, payload map[string]string)
	Start(ctx context.Context, recipeID, postID string, payload map[string]string) (Run, error)
	Run(ctx context.Context, id string) (Run, error)
	Runs(ctx context.Context, recipeID, postID string, limit int) ([]Run, error)
	StepKinds() []StepKind
}
