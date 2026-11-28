package graph

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const maxExport = 20 << 10

var errParked = errors.New("waiting")

type stepEnv struct {
	st   *runState
	step contract.RecipeStep
	row  contract.RunStep
	with map[string]string
}

func (e *stepEnv) postID() string { return e.st.run.PostID }

func say(format string, args ...any) error { return fmt.Errorf(format, args...) }

func missing(what string) error {
	return say("This step needs %s, which is not running in this copy of FormSocial.", what)
}

func (s *Service) scope(ctx context.Context, st *runState) *scope {
	sc := &scope{trigger: st.trig.Payload, steps: map[string]map[string]any{}, runID: st.run.ID, recipeID: st.run.RecipeID, recipeName: st.rc.RecipeName}
	sc.post = s.post(ctx, st.run.PostID)
	for _, row := range st.rows {
		if row.Status == "done" || row.Status == "failed" {
			sc.steps[row.StepID] = outputMap(row.Output)
		}
	}
	return sc
}

func (s *Service) exec(ctx context.Context, e *stepEnv) (out map[string]any, err error) {
	defer func() {
		if v := recover(); v != nil {
			out, err = nil, say("The step stopped unexpectedly: %v", v)
		}
	}()
	spec, ok := specFor(e.step.Kind)
	if !ok {
		return nil, say("FormSocial does not know the step kind %q.", e.step.Kind)
	}
	if spec.needsPost && e.postID() == "" {
		return nil, say("This step needs a post, and this run has none. Start the recipe from a post, or put a draft_post step before this one.")
	}
	switch e.step.Kind {
	case "render":
		return s.stepRender(ctx, e)
	case "publish":
		return s.stepPublish(ctx, e)
	case "webhook":
		return s.stepWebhook(ctx, e)
	case "set_status":
		return s.stepStatus(ctx, e)
	case "wait_hook":
		return waitHook(e)
	case "wait_minutes":
		return waitMinutes(e)
	case "request_review":
		return s.stepReview(ctx, e)
	case "export_review":
		return s.stepExport(ctx, e)
	case "draft_post":
		return s.stepDraft(ctx, e)
	case "note":
		return map[string]any{"text": e.with["text"]}, nil
	}
	return nil, say("FormSocial does not know the step kind %q.", e.step.Kind)
}

func minutes(v string, def, max int) (int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > max {
		return 0, say("The number of minutes came out as %q. Use a whole number from 1 to %d.", v, max)
	}
	return n, nil
}

func waitHook(e *stepEnv) (map[string]any, error) {
	hook := strings.TrimSpace(e.with["hook_id"])
	if hook == "" {
		return nil, say("Choose the incoming hook to wait for.")
	}
	n, err := minutes(e.with["timeout_minutes"], 1440, 43200)
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(time.Duration(n) * time.Minute).UnixMilli()
	return map[string]any{"waiting_for": "hook", "hook_id": hook, "event": strings.TrimSpace(e.with["event"]), "until": until, "minutes": n}, errParked
}

func waitMinutes(e *stepEnv) (map[string]any, error) {
	n, err := minutes(e.with["minutes"], 0, 10080)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, say("Say how many minutes to wait.")
	}
	until := time.Now().Add(time.Duration(n) * time.Minute).UnixMilli()
	return map[string]any{"waiting_for": "time", "until": until, "minutes": n}, errParked
}

func (s *Service) stepWebhook(ctx context.Context, e *stepEnv) (map[string]any, error) {
	h := s.svc().Hooks
	if h == nil {
		return nil, missing("outgoing webhooks")
	}
	event := strings.TrimSpace(e.with["event"])
	if event == "" {
		event = e.st.trig.Kind
	}
	data := map[string]any{
		"event": event, "run_id": e.st.run.ID, "recipe_id": e.st.run.RecipeID, "recipe_name": e.st.rc.RecipeName,
		"trigger": e.st.trig.Kind, "payload": e.st.trig.Payload, "message": e.with["message"],
		"chain": append(append([]string{}, e.st.rc.Chain...), e.st.run.RecipeID),
	}
	if p := s.post(ctx, e.postID()); p != nil {
		data["post"] = map[string]any{"id": p.ID, "title": p.Title, "caption": p.Caption, "status": p.Status, "app_id": p.AppID, "series": p.Series, "publish_at": p.PublishAt}
	}
	d, err := h.Send(ctx, strings.TrimSpace(e.with["hook_id"]), event, data)
	out := map[string]any{"delivery_id": d.ID, "status_code": d.StatusCode, "state": d.State}
	if err != nil {
		return out, say("The webhook was not sent: %s", err.Error())
	}
	if d.StatusCode < 200 || d.StatusCode > 299 {
		extra := ""
		if d.Error != "" {
			extra = " " + d.Error
		}
		return out, say("The webhook answered with status %d, so the other side did not take it.%s Check the receiving end, then retry.", d.StatusCode, extra)
	}
	return out, nil
}

func (s *Service) stepStatus(ctx context.Context, e *stepEnv) (map[string]any, error) {
	ps := s.svc().Posts
	if ps == nil {
		return nil, missing("posts")
	}
	want := strings.TrimSpace(e.with["status"])
	if !postStatuses[want] {
		return nil, say("The status came out as %q, which is not a post status.", want)
	}
	p, err := ps.Get(ctx, e.postID())
	if err != nil {
		return nil, err
	}
	from := p.Status
	if from == want {
		return map[string]any{"status": want, "from": from, "note": "The post was already " + want + "."}, nil
	}
	if want == "published" && from == "approved" {
		at := store.Now() + 60_000
		if p, err = ps.Update(ctx, p.ID, contract.PostPatch{Rev: p.Rev, PublishAt: &at}); err != nil {
			return nil, err
		}
		if _, err = ps.SetStatus(ctx, p.ID, "scheduled"); err != nil {
			return nil, err
		}
	}
	if p, err = ps.SetStatus(ctx, p.ID, want); err != nil {
		return nil, err
	}
	return map[string]any{"status": p.Status, "from": from}, nil
}

func (s *Service) stepReview(ctx context.Context, e *stepEnv) (map[string]any, error) {
	rv := s.svc().Reviews
	if rv == nil {
		return nil, missing("reviews")
	}
	r, err := rv.Request(ctx, e.postID(), strings.TrimSpace(e.with["reviewer_id"]), e.with["note"])
	if err != nil {
		return nil, err
	}
	return map[string]any{"review_id": r.ID, "reviewer_id": r.ReviewerID, "state": r.State}, nil
}

func (s *Service) stepExport(ctx context.Context, e *stepEnv) (map[string]any, error) {
	rv := s.svc().Reviews
	if rv == nil {
		return nil, missing("reviews")
	}
	var buf bytes.Buffer
	if err := rv.ExportMarkdown(ctx, &buf, []string{e.postID()}); err != nil {
		return nil, err
	}
	md := buf.String()
	full := len(md)
	md = cut(md, maxExport)
	return map[string]any{"markdown": md, "bytes": full, "truncated": len(md) < full}, nil
}

func (s *Service) stepDraft(ctx context.Context, e *stepEnv) (map[string]any, error) {
	ps := s.svc().Posts
	if ps == nil {
		return nil, missing("posts")
	}
	title := strings.TrimSpace(e.with["title"])
	if title == "" {
		title = strings.TrimSpace(e.with["title_fallback"])
	}
	if title == "" {
		return nil, say("The title came out empty, so no post was made. Check the title field and what the trigger sent.")
	}
	title = cut(title, 300)
	p, err := ps.Create(ctx, contract.Post{Title: title, Caption: strings.TrimSpace(e.with["caption"]), AppID: strings.TrimSpace(e.with["app_id"]), Series: strings.TrimSpace(e.with["series"]), Status: "draft"})
	if err != nil {
		return nil, err
	}
	_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE runs SET post_id = ? WHERE id = ? AND post_id IS NULL`, p.ID, e.st.run.ID)
	return map[string]any{"post_id": p.ID, "title": p.Title}, nil
}
