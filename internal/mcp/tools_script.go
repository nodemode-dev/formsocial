package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type beatIn struct {
	ID       string  `json:"id"`
	ScriptID string  `json:"script_id"`
	Position *int    `json:"position"`
	StartMS  *int64  `json:"start_ms"`
	EndMS    *int64  `json:"end_ms"`
	OnScreen *string `json:"on_screen"`
	Line     *string `json:"line"`
}

func (b beatIn) onto(dst *contract.Beat) {
	set(&dst.Position, b.Position)
	set(&dst.StartMS, b.StartMS)
	set(&dst.EndMS, b.EndMS)
	set(&dst.OnScreen, b.OnScreen)
	set(&dst.Line, b.Line)
}

func (s *Service) scriptSave(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID       string    `json:"id"`
		Rev      *int      `json:"rev"`
		PostID   *string   `json:"post_id"`
		Number   *string   `json:"number"`
		Title    *string   `json:"title"`
		LengthMS *int64    `json:"length_ms"`
		FullRead *string   `json:"full_read"`
		VoiceID  *string   `json:"voice_id"`
		ModelID  *string   `json:"model_id"`
		Status   *string   `json:"status"`
		Beats    *[]beatIn `json:"beats"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.scripts()
	if err != nil {
		return nil, "", err
	}
	var sc contract.Script
	if in.ID != "" {
		if in.Rev == nil {
			return nil, "", fail("give the script's rev from script_get when changing it")
		}
		if sc, err = svc.Get(ctx, in.ID); err != nil {
			return nil, "", err
		}
	} else if in.PostID == nil || *in.PostID == "" {
		return nil, "", fail("give the post id for a new script")
	}
	set(&sc.Rev, in.Rev)
	set(&sc.PostID, in.PostID)
	set(&sc.Number, in.Number)
	set(&sc.Title, in.Title)
	set(&sc.LengthMS, in.LengthMS)
	set(&sc.FullRead, in.FullRead)
	set(&sc.VoiceID, in.VoiceID)
	set(&sc.ModelID, in.ModelID)
	set(&sc.Status, in.Status)
	if in.Beats != nil {
		have := map[string]contract.Beat{}
		for _, b := range sc.Beats {
			have[b.ID] = b
		}
		beats := make([]contract.Beat, 0, len(*in.Beats))
		for i, b := range *in.Beats {
			nb := contract.Beat{ScriptID: sc.ID}
			if b.ID != "" {
				old, ok := have[b.ID]
				if !ok {
					return nil, "", fail("this script has no beat with id " + b.ID)
				}
				nb = old
			}
			nb.Position = i
			b.onto(&nb)
			beats = append(beats, nb)
		}
		sc.Beats = beats
	}
	out, err := svc.Save(ctx, sc)
	if err != nil {
		return nil, "", err
	}
	out.Beats = orEmpty(out.Beats)
	return out, fmt.Sprintf("Saved script %q (id %s) with %s; its rev is now %d.", out.Title, out.ID, plural(len(out.Beats), "beat", "beats"), out.Rev), nil
}

func (s *Service) beatSave(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in beatIn
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.scripts()
	if err != nil {
		return nil, "", err
	}
	var b contract.Beat
	if in.ID != "" {
		if b, err = svc.Beat(ctx, in.ID); err != nil {
			return nil, "", err
		}
	} else {
		if err := need("the script id for a new beat", in.ScriptID); err != nil {
			return nil, "", err
		}
		b.ScriptID = in.ScriptID
	}
	in.onto(&b)
	out, err := svc.SaveBeat(ctx, b)
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("Saved beat %d (id %s), %d to %d ms.", out.Position, out.ID, out.StartMS, out.EndMS), nil
}

func (s *Service) reviewRequest(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID     string `json:"post_id"`
		ReviewerID string `json:"reviewer_id"`
		Note       string `json:"note"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("the reviewer's user id", in.ReviewerID); err != nil {
		return nil, "", err
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	rv, err := svc.Request(ctx, in.PostID, in.ReviewerID, in.Note)
	if err != nil {
		return nil, "", err
	}
	return rv, "Asked for a review (id " + rv.ID + ").", nil
}

func (s *Service) reviewDecide(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ReviewID string `json:"review_id"`
		State    string `json:"state"`
		Note     string `json:"note"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the review id", in.ReviewID); err != nil {
		return nil, "", err
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	rv, err := svc.Decide(ctx, in.ReviewID, in.State, in.Note)
	if err != nil {
		return nil, "", err
	}
	return rv, "The review is now " + rv.State + ".", nil
}

func (s *Service) commentAdd(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostID     string `json:"post_id"`
		Body       string `json:"body"`
		TargetKind string `json:"target_kind"`
		TargetID   string `json:"target_id"`
		ParentID   string `json:"parent_id"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("the comment text", in.Body); err != nil {
		return nil, "", err
	}
	if in.TargetKind == "" {
		in.TargetKind = "post"
	}
	if in.TargetKind == "post" && in.TargetID == "" {
		in.TargetID = in.PostID
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	c, err := svc.Comment(ctx, contract.Comment{PostID: in.PostID, TargetKind: in.TargetKind, TargetID: in.TargetID, ParentID: in.ParentID, AuthorID: caller(ctx).UserID, Body: in.Body})
	if err != nil {
		return nil, "", err
	}
	return c, "Added the comment (id " + c.ID + ").", nil
}

func (s *Service) commentResolve(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID       string `json:"id"`
		Resolved *bool  `json:"resolved"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the comment id", in.ID); err != nil {
		return nil, "", err
	}
	resolved := in.Resolved == nil || *in.Resolved
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	if err := svc.Resolve(ctx, in.ID, resolved); err != nil {
		return nil, "", err
	}
	line := "Marked the comment resolved."
	if !resolved {
		line = "Opened the comment again."
	}
	return map[string]any{"id": in.ID, "resolved": resolved}, line, nil
}

func (s *Service) dictionarySet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Rules []contract.DictionaryRule `json:"rules"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if in.Rules == nil {
		return nil, "", fail("give the rules; send an empty list to remove every rule")
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	if err := svc.SetDictionary(ctx, in.Rules); err != nil {
		return nil, "", err
	}
	return map[string]any{"rules": in.Rules}, "Saved " + plural(len(in.Rules), "rule", "rules") + ".", nil
}
