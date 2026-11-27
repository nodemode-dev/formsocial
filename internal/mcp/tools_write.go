package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func init() { toolGroup(2, (*Service).registerWrite) }

func (s *Service) registerWrite() {
	s.add(&Tool{Name: "post_create", Title: "Create a post",
		Description: "Makes a new draft post about an app. Returns the post with its id and rev. Add platform texts afterwards with variant_save.",
		Props: map[string]any{"app_id": str("App id from apps_list"), "series": str("Series name, if the post belongs to one"), "title": str("Short working title"),
			"caption": str("The main caption"), "publish_at": intp("Planned publish time, Unix milliseconds; 0 for none")},
		Required: []string{"title"}, Handler: s.postCreate})
	s.add(&Tool{Name: "post_update", Title: "Edit a post", Idempotent: true,
		Description: "Changes some fields of a post. Send the rev from your last read; fields you leave out stay as they are. If the rev is stale, read the post again with post_get and retry. Returns the post with its new rev.",
		Props: map[string]any{"id": str("Post id"), "rev": intp("The rev you last read"), "app_id": str("New app id"), "series": str("New series"),
			"title": str("New title"), "caption": str("New caption"), "publish_at": intp("New publish time, Unix milliseconds")},
		Required: []string{"id", "rev"}, Handler: s.postUpdate})
	s.add(&Tool{Name: "post_set_status", Title: "Set post status", Idempotent: true,
		Description: "Moves a post to another status, for example from draft to in_review or to archived. Returns the post.",
		Props:       map[string]any{"id": str("Post id"), "status": enum("New status", "draft", "in_review", "approved", "scheduled", "published", "archived")},
		Required:    []string{"id", "status"}, Handler: s.postSetStatus})
	s.add(&Tool{Name: "variant_save", Title: "Save a platform text",
		Description: "Creates or changes a post's text for one platform. Leave id out to create one. To change one, give its id and rev from post_get; fields you leave out stay as they are. Returns the variant with its character count and limit.",
		Props: map[string]any{"post_id": str("Post id"), "id": str("Variant id, to change an existing one"), "rev": intp("The variant's rev, when changing one"),
			"platform": str("Platform id from platforms_list"), "label": str("Short label, for example Main or Short cut"), "body": str("The post text"),
			"link": str("Link that goes with the text"), "asset_id": str("Asset to post with this text"), "position": intp("Order among the post's variants")},
		Required: []string{"post_id"}, Handler: s.variantSave})
	s.add(&Tool{Name: "variant_delete", Title: "Delete a platform text", Destructive: true, Idempotent: true,
		Description: "Removes one platform text from a post for good.",
		Props:       map[string]any{"id": str("Variant id")}, Required: []string{"id"}, Handler: s.variantDelete})
	s.add(&Tool{Name: "post_attach_asset", Title: "Attach media to a post", Idempotent: true,
		Description: "Attaches a library asset to a post as a clip (a video to put sound on), a still, or the cover.",
		Props: map[string]any{"post_id": str("Post id"), "asset_id": str("Asset id from assets_list"),
			"role": enum("What the asset is for; default clip", "clip", "still", "cover"), "position": intp("Order among the post's assets")},
		Required: []string{"post_id", "asset_id"}, Handler: s.postAttach})
	s.add(&Tool{Name: "script_save", Title: "Save a script",
		Description: "Creates or changes a voice-over script and, if beats is given, replaces its beats. Leave id out to create one for a post. To change one, give id and rev from script_get; fields you leave out stay as they are. Returns the script with its beats and new rev.",
		Props: map[string]any{"id": str("Script id, to change an existing one"), "rev": intp("The rev you last read, when changing one"), "post_id": str("Post the script belongs to"),
			"number": str("Script number, for example 03"), "title": str("Title"), "length_ms": intp("Planned length in milliseconds"),
			"full_read": str("The whole text as one read"), "voice_id": str("ElevenLabs voice id"), "model_id": str("ElevenLabs model id"),
			"status": enum("Script status", "proposed", "approved", "voiced", "rendered"), "beats": list("The beats in order; replaces all beats. Give a beat's id to keep it and its chosen take", beatSchema(false))},
		Handler: s.scriptSave})
	s.add(&Tool{Name: "beat_save", Title: "Save a beat",
		Description: "Creates or changes one beat of a script: its time window, the words on screen and the line to speak. Leave id out to add a beat. Fields you leave out stay as they are. Returns the beat.",
		Props:       beatSchema(true)["properties"].(map[string]any), Handler: s.beatSave})
	s.add(&Tool{Name: "review_request", Title: "Ask for a review",
		Description: "Asks a person to review a post, with an optional note. Returns the review request.",
		Props:       map[string]any{"post_id": str("Post id"), "reviewer_id": str("User id of the reviewer"), "note": str("What to look at")},
		Required:    []string{"post_id", "reviewer_id"}, Handler: s.reviewRequest})
	s.add(&Tool{Name: "review_decide", Title: "Decide a review",
		Description: "Approves a review request, asks for changes, or withdraws it, with an optional note. Returns the review.",
		Props:       map[string]any{"review_id": str("Review id"), "state": enum("The decision", "approved", "changes_requested", "withdrawn"), "note": str("Why, or what to change")},
		Required:    []string{"review_id", "state"}, Handler: s.reviewDecide})
	s.add(&Tool{Name: "comment_add", Title: "Add a comment",
		Description: "Adds a comment to a post, or to one of its variants, beats, takes or renders. Give parent_id to answer another comment. Returns the comment.",
		Props: map[string]any{"post_id": str("Post id"), "body": str("The comment"), "target_kind": enum("What the comment is on; default post", "post", "variant", "beat", "take", "render"),
			"target_id": str("Id of the variant, beat, take or render"), "parent_id": str("Comment this answers")},
		Required: []string{"post_id", "body"}, Handler: s.commentAdd})
	s.add(&Tool{Name: "comment_resolve", Title: "Resolve a comment", Idempotent: true,
		Description: "Marks a comment as resolved, or open again with resolved false.",
		Props:       map[string]any{"id": str("Comment id"), "resolved": boolp("Default true")}, Required: []string{"id"}, Handler: s.commentResolve})
	s.add(&Tool{Name: "dictionary_set", Title: "Replace the dictionary", Destructive: true, Idempotent: true,
		Description: "Replaces every pronunciation rule with the list you send (read dictionary_get first and send the whole list back with your change). Rules apply before text is spoken.",
		Props: map[string]any{"rules": list("All the rules", obj("A rule", map[string]any{"find": str("Word to find"), "say": str("How to say it"),
			"case_sensitive": boolp("Match case exactly")}, "find", "say"))},
		Required: []string{"rules"}, Handler: s.dictionarySet})
}

func beatSchema(top bool) map[string]any {
	props := map[string]any{"position": intp("Order in the script, from 0"), "start_ms": intp("Start of the window, milliseconds"),
		"end_ms": intp("End of the window, milliseconds"), "on_screen": str("Words shown on screen"), "line": str("The line to speak")}
	props["id"] = str("Beat id, to change an existing one and keep its chosen take")
	if top {
		props["script_id"] = str("Script the beat belongs to, when adding one")
	}
	return obj("A beat", props)
}

func (s *Service) postCreate(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		AppID     string `json:"app_id"`
		Series    string `json:"series"`
		Title     string `json:"title"`
		Caption   string `json:"caption"`
		PublishAt int64  `json:"publish_at"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	p, err := svc.Create(ctx, contract.Post{AppID: in.AppID, Series: in.Series, Title: in.Title, Caption: in.Caption, PublishAt: in.PublishAt, Status: "draft", CreatedBy: caller(ctx).UserID})
	if err != nil {
		return nil, "", err
	}
	return p, fmt.Sprintf("Created post %q with id %s.", p.Title, p.ID), nil
}

func (s *Service) postUpdate(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID string `json:"id"`
		contract.PostPatch
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	p, err := svc.Update(ctx, in.ID, in.PostPatch)
	if err != nil {
		return nil, "", err
	}
	return p, fmt.Sprintf("Saved post %q; its rev is now %d.", p.Title, p.Rev), nil
}

func (s *Service) postSetStatus(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	p, err := svc.SetStatus(ctx, in.ID, in.Status)
	if err != nil {
		return nil, "", err
	}
	return p, fmt.Sprintf("Post %q is now %s.", p.Title, p.Status), nil
}

func (s *Service) variantSave(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID   string  `json:"post_id"`
		ID       string  `json:"id"`
		Rev      *int    `json:"rev"`
		Platform *string `json:"platform"`
		Label    *string `json:"label"`
		Body     *string `json:"body"`
		Link     *string `json:"link"`
		AssetID  *string `json:"asset_id"`
		Position *int    `json:"position"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	v := contract.Variant{PostID: in.PostID}
	if in.ID != "" {
		if in.Rev == nil {
			return nil, "", fail("give the variant's rev from post_get when changing it")
		}
		p, err := svc.Get(ctx, in.PostID)
		if err != nil {
			return nil, "", err
		}
		found := false
		for _, have := range p.Variants {
			if have.ID == in.ID {
				v, found = have, true
				break
			}
		}
		if !found {
			return nil, "", fail("that post has no variant with id " + in.ID)
		}
	}
	set(&v.Rev, in.Rev)
	set(&v.Platform, in.Platform)
	set(&v.Label, in.Label)
	set(&v.Body, in.Body)
	set(&v.Link, in.Link)
	set(&v.AssetID, in.AssetID)
	set(&v.Position, in.Position)
	if v.Platform == "" {
		return nil, "", fail("give the platform")
	}
	out, err := svc.SaveVariant(ctx, v)
	if err != nil {
		return nil, "", err
	}
	line := fmt.Sprintf("Saved the %s text: %d of %d characters.", out.Platform, out.Count, out.Limit)
	if out.Limit > 0 && out.Count > out.Limit {
		line += fmt.Sprintf(" It is %d too long.", out.Count-out.Limit)
	}
	return out, line, nil
}

func (s *Service) variantDelete(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the variant id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	if err := svc.DeleteVariant(ctx, in.ID); err != nil {
		return nil, "", err
	}
	return map[string]any{"deleted": in.ID}, "Deleted the variant.", nil
}

func (s *Service) postAttach(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID   string `json:"post_id"`
		AssetID  string `json:"asset_id"`
		Role     string `json:"role"`
		Position int    `json:"position"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("the asset id", in.AssetID); err != nil {
		return nil, "", err
	}
	if in.Role == "" {
		in.Role = "clip"
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	if err := svc.AttachAsset(ctx, in.PostID, in.AssetID, in.Role, in.Position); err != nil {
		return nil, "", err
	}
	return map[string]any{"post_id": in.PostID, "asset_id": in.AssetID, "role": in.Role, "position": in.Position}, "Attached the asset as " + in.Role + ".", nil
}
