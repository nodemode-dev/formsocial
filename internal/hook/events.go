package hook

import "github.com/nodemode-dev/formsocial/internal/contract"

type eventInfo struct {
	Name    string `json:"name"`
	Help    string `json:"help"`
	Example any    `json:"example"`
}

const (
	exampleTime = int64(1764316800000)
	examplePost = "7f3a9c2e41b0d5e6a8c91b24"
)

func catalogue() []eventInfo {
	post := contract.Post{ID: examplePost, AppID: "formcut", Series: "launch", Title: "FormCut 2 is out", Caption: "Cut video in your browser.", Status: "approved", Rev: 4, CreatedBy: "u1", CreatedAt: exampleTime - 86400000, UpdatedAt: exampleTime}
	review := contract.Review{ID: "r9", PostID: examplePost, RequestedBy: "u1", ReviewerID: "u2", State: "open", Note: "Please check the caption.", CreatedAt: exampleTime}
	decided := review
	decided.State, decided.Note, decided.DecidedAt = "approved", "Looks good.", exampleTime+600000
	render := contract.Render{ID: "rd1", PostID: examplePost, MixID: "m1", SourceAssetID: "a1", OutputAssetID: "a2", Status: "ready", JobID: "j1", CreatedAt: exampleTime, FinishedAt: exampleTime + 42000}
	pub := contract.Publication{ID: "p1", PostID: examplePost, VariantID: "v1", AccountID: "acc1", Platform: "x", AssetID: "a2", State: contract.PublicationPublished, RemoteID: "1862000000000000000", RemoteURL: "https://x.com/nodemode_ai/status/1862000000000000000", CreatedBy: "u1", CreatedAt: exampleTime, FinishedAt: exampleTime + 3000}
	failed := pub
	failed.State, failed.RemoteID, failed.RemoteURL, failed.Error = contract.PublicationFailed, "", "", "X refused the post: the text is too long."
	run := contract.Run{ID: "run1", RecipeID: "rc1", PostID: examplePost, Trigger: contract.TriggerPostApproved, Status: "done", StartedAt: exampleTime, FinishedAt: exampleTime + 90000}
	return []eventInfo{
		{contract.EventPostCreated, "A post was made.", post},
		{contract.EventPostStatus, "A post moved to a new status, for example approved or published.", post},
		{contract.EventReviewRequested, "Someone asked for a review of a post.", review},
		{contract.EventReviewDecided, "A reviewer approved a post or asked for changes.", decided},
		{contract.EventRenderReady, "A video with its audio finished rendering.", render},
		{contract.EventPublicationDone, "A post went out to a platform, or is waiting there.", pub},
		{contract.EventPublicationFailed, "A platform refused a post.", failed},
		{contract.EventRunFinished, "A recipe run finished.", run},
		{contract.EventHookReceived, "An incoming hook took a call.", map[string]any{"hook_id": "h1", "hook_name": "GitHub releases", "kind": "github", "event": "release", "delivery_id": "d1", "payload": map[string]any{"action": "published"}}},
	}
}
