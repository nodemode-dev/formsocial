package graph

import "github.com/nodemode-dev/formsocial/internal/contract"

type field struct {
	name, label, help string
	required          bool
}

type kindSpec struct {
	kind, title, help string
	fields            []field
	needsPost         bool
}

var whenField = field{"when", "Only when", "Leave empty to always run. Otherwise the step runs only when this text, after placeholders are filled, is not empty, 0, no or false. Example: {{steps.publish.published}}.", false}

var kindSpecs = []kindSpec{
	{"render", "Render every size", "Puts the post's audio into every size of its video and waits until all of them are done.", nil, true},
	{"publish", "Publish", "Publishes the post and waits for the result. A hand-off (a link you open to finish posting) counts as done, and its note is kept.", []field{
		{"platform", "Platform", "One platform id, for example x or discord.", false},
		{"platforms", "Platforms", "Several platform ids separated by commas, or all for every platform the post has a version for. Empty means all.", false},
		{"account_id", "Account", "The account to post from. Empty uses the platform's default account.", false},
		{"dry_run", "Dry run", "yes to prepare everything without posting.", false},
	}, true},
	{"webhook", "Send a webhook", "Sends the post and run details to one of your outgoing webhooks. It fails when the other side does not answer with a 2xx status.", []field{
		{"hook_id", "Webhook", "The outgoing webhook to send to.", true},
		{"event", "Event name", "The event name the other side sees. Empty uses the trigger name.", false},
		{"message", "Message", "Extra text to send, for example {{post.title}} is ready.", false},
	}, false},
	{"set_status", "Set the post status", "Moves the post to a new status, for example published.", []field{
		{"status", "Status", "draft, in_review, approved, scheduled, published or archived.", true},
	}, true},
	{"wait_hook", "Wait for a hook", "Pauses the run until an incoming hook arrives, then carries on. Its fields can be read by later steps.", []field{
		{"hook_id", "Incoming hook", "The incoming hook to wait for.", true},
		{"event", "Event name", "Only an arrival with this event name counts. Empty means any.", false},
		{"timeout_minutes", "Give up after (minutes)", "How long to wait before the step fails. Empty means 1440 (one day).", false},
	}, false},
	{"wait_minutes", "Wait", "Pauses the run for a number of minutes. The wait survives a restart.", []field{
		{"minutes", "Minutes", "A whole number from 1 to 10080 (one week).", true},
	}, false},
	{"request_review", "Ask for a review", "Asks someone to review the post.", []field{
		{"reviewer_id", "Reviewer", "The person who should review it.", true},
		{"note", "Note", "A short note for the reviewer.", false},
	}, true},
	{"export_review", "Write the review sheet", "Writes the post's review sheet (markdown) into the step output, up to 20 KB, so a later step can send it.", nil, true},
	{"draft_post", "Make a draft post", "Makes a new draft post. Later steps in the run work on that post.", []field{
		{"title", "Title", "The post title, for example {{trigger.release.name}}.", true},
		{"title_fallback", "Title if empty", "Used when the title comes out empty, for example Release {{trigger.release.tag_name}}.", false},
		{"caption", "Caption", "The post caption.", false},
		{"app_id", "App", "The app the post is about. Empty means none.", false},
		{"series", "Series", "The series name. Empty means none.", false},
	}, false},
	{"note", "Write a note", "Writes a line of text into the run log.", []field{
		{"text", "Text", "The text to write. Placeholders are filled in.", true},
	}, false},
}

func specFor(kind string) (kindSpec, bool) {
	for _, k := range kindSpecs {
		if k.kind == kind {
			return k, true
		}
	}
	return kindSpec{}, false
}

func (k kindSpec) field(name string) (field, bool) {
	if name == whenField.name {
		return whenField, true
	}
	for _, f := range k.fields {
		if f.name == name {
			return f, true
		}
	}
	return field{}, false
}

func toFields(list []field) []contract.CredentialField {
	out := make([]contract.CredentialField, 0, len(list))
	for _, f := range list {
		need := "optional"
		if f.required {
			need = "required"
		}
		out = append(out, contract.CredentialField{Name: f.name, Label: f.label, Help: f.help, Filled: need})
	}
	return out
}

func stepKinds() []contract.StepKind {
	out := make([]contract.StepKind, 0, len(kindSpecs))
	for _, k := range kindSpecs {
		out = append(out, contract.StepKind{Kind: k.kind, Title: k.title, Help: k.help, Fields: toFields(append(append([]field{}, k.fields...), whenField))})
	}
	return out
}

type TriggerKind struct {
	Kind   string                     `json:"kind"`
	Title  string                     `json:"title"`
	Help   string                     `json:"help"`
	Fields []contract.CredentialField `json:"fields"`
}

var triggerSpecs = []struct {
	kind, title, help string
	fields            []field
}{
	{contract.TriggerPostApproved, "A post is approved", "Runs when a reviewer approves a post.", nil},
	{contract.TriggerReviewRequested, "A review is requested", "Runs when someone asks for a review of a post. The trigger carries reviewer_id and note.", nil},
	{contract.TriggerPublishTime, "Publish time is reached", "Runs once when a scheduled post reaches its publish time. FormSocial checks every 30 seconds.", nil},
	{contract.TriggerHookReceived, "An incoming hook arrives", "Runs when one of your incoming hooks receives a call. Its JSON fields can be read as {{trigger.<field>}}, with dots for nested fields.", []field{
		{"hook_id", "Incoming hook", "Only this incoming hook. Empty means any.", false},
		{"hook_kind", "Hook kind", "Only hooks of this kind, for example github. Empty means any.", false},
		{"event", "Event name", "Only this event name, for example release. Empty means any.", false},
	}},
	{contract.TriggerManual, "Started by hand", "Runs only when someone presses Run for a post.", nil},
}

func triggerKnown(kind string) bool {
	for _, t := range triggerSpecs {
		if t.kind == kind {
			return true
		}
	}
	return false
}

func triggerOption(kind, name string) bool {
	if name == "kind" {
		return true
	}
	for _, t := range triggerSpecs {
		if t.kind != kind {
			continue
		}
		for _, f := range t.fields {
			if f.name == name {
				return true
			}
		}
	}
	return false
}

func triggerList() []TriggerKind {
	out := make([]TriggerKind, 0, len(triggerSpecs))
	for _, t := range triggerSpecs {
		out = append(out, TriggerKind{Kind: t.kind, Title: t.title, Help: t.help, Fields: toFields(t.fields)})
	}
	return out
}
