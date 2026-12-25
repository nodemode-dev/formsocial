package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func chainOf(ctx context.Context, payload map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if c, ok := ctx.Value(chainKey{}).([]string); ok {
		for _, id := range c {
			add(id)
		}
	}
	for _, id := range strings.Split(payload["chain"], ",") {
		add(id)
	}
	return out
}

var system = &contract.Principal{Name: "Recipes", Role: "owner", Via: "recipe"}

func (s *Service) Fire(ctx context.Context, trigger, postID string, payload map[string]string) {
	if s.closing.Load() {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		_, refused := s.FireSync(ctx, trigger, postID, payload)
		for _, why := range refused {
			s.d.Log.Warn("recipe not started", "trigger", trigger, "post", postID, "why", why)
		}
	}()
}

func (s *Service) FireSync(ctx context.Context, trigger, postID string, payload map[string]string) ([]contract.Run, []string) {
	return s.fire(ctx, trigger, postID, payload, nil)
}

func (s *Service) fire(ctx context.Context, trigger, postID string, payload map[string]string, skip func(contract.Recipe) bool) ([]contract.Run, []string) {
	if payload == nil {
		payload = map[string]string{}
	}
	started, refused := []contract.Run{}, []string{}
	recipes, err := s.enabledFor(ctx, trigger)
	if err != nil || len(recipes) == 0 {
		if err != nil {
			refused = append(refused, err.Error())
		}
		return started, refused
	}
	chain := chainOf(ctx, payload)
	if len(chain) >= maxChain {
		return started, append(refused, fmt.Sprintf("No recipe was started: this %s event came from a chain of %d recipe runs, and FormSocial stops at %d so recipes cannot loop forever.", trigger, len(chain), maxChain))
	}
	post := s.post(ctx, postID)
	for _, rec := range recipes {
		if !triggerMatches(rec, payload) || !conditionHolds(rec.Graph.If, post, payload) {
			continue
		}
		if skip != nil && skip(rec) {
			continue
		}
		if contains(chain, rec.ID) {
			refused = append(refused, fmt.Sprintf("Recipe %q was not started: one of its own steps caused this %s event, and starting it again would loop.", rec.Name, trigger))
			continue
		}
		run, err := s.startRun(ctx, rec, postID, trigger, payload, chain)
		if err != nil {
			refused = append(refused, fmt.Sprintf("Recipe %q could not start: %s", rec.Name, err.Error()))
			continue
		}
		started = append(started, run)
	}
	return started, refused
}

func triggerMatches(rec contract.Recipe, payload map[string]string) bool {
	for k, want := range rec.Graph.Trigger {
		if k == "kind" || want == "" {
			continue
		}
		if payload[k] != want {
			return false
		}
	}
	return true
}

func conditionHolds(cond map[string]string, post *contract.Post, payload map[string]string) bool {
	for k, want := range cond {
		if key, ok := strings.CutPrefix(k, "trigger."); ok {
			if payload[key] != want {
				return false
			}
			continue
		}
		if post == nil {
			return false
		}
		switch k {
		case "app_id":
			if post.AppID != want {
				return false
			}
		case "series":
			if post.Series != want {
				return false
			}
		case "status":
			if post.Status != want {
				return false
			}
		case "has_platform":
			found := false
			for _, v := range post.Variants {
				found = found || v.Platform == want
			}
			if !found {
				return false
			}
		case "has_video":
			found := false
			for _, a := range post.Assets {
				found = found || a.Kind == "video"
			}
			if found != (want == "true") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *Service) Start(ctx context.Context, recipeID, postID string, payload map[string]string) (contract.Run, error) {
	rec, err := s.Get(ctx, recipeID)
	if err != nil {
		return contract.Run{}, err
	}
	if payload == nil {
		payload = map[string]string{}
	}
	chain := chainOf(ctx, payload)
	if contains(chain, rec.ID) || len(chain) >= maxChain {
		return contract.Run{}, httpx.Fail(http.StatusConflict, "loop", fmt.Sprintf("Recipe %q was not started, because a run of it led here and starting it again would loop.", rec.Name))
	}
	return s.startRun(ctx, rec, postID, contract.TriggerManual, payload, chain)
}

func (s *Service) startRun(ctx context.Context, rec contract.Recipe, postID, kind string, payload map[string]string, chain []string) (contract.Run, error) {
	if s.closing.Load() {
		return contract.Run{}, httpx.Fail(http.StatusServiceUnavailable, "closing", "FormSocial is shutting down. Start the recipe again once it is back.")
	}
	if probs := Check(rec.TriggerKind, rec.Graph, true); len(probs) > 0 {
		return contract.Run{}, badGraph(probs)
	}
	if postID != "" {
		if s.svc().Posts == nil {
			return contract.Run{}, httpx.Fail(http.StatusServiceUnavailable, "no_posts", "Posts are not available in this copy of FormSocial, so a run for a post cannot start.")
		}
		if _, err := s.svc().Posts.Get(ctx, postID); err != nil {
			return contract.Run{}, err
		}
	}
	by := contract.PrincipalFrom(ctx)
	if by == nil {
		by = system
	}
	clean := map[string]string{}
	for k, v := range payload {
		clean[k] = v
	}
	rc := runContext{Graph: rec.Graph, RecipeName: rec.Name, Chain: chain, By: by}
	id, now := store.NewID(), store.Now()
	var post any
	if postID != "" {
		post = postID
	}
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO runs (id, recipe_id, post_id, trigger, status, started_at, context) VALUES (?, ?, ?, ?, 'running', ?, ?)`,
			id, rec.ID, post, jsonText(triggerDoc{Kind: kind, Payload: clean}), now, jsonText(rc)); err != nil {
			return err
		}
		for i, st := range rec.Graph.Steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO run_steps (id, run_id, position, step_id, kind, status) VALUES (?, ?, ?, ?, ?, 'pending')`,
				store.NewID(), id, i, st.ID, st.Kind); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return contract.Run{}, err
	}
	s.tellRun(id)
	s.resume(id)
	return s.Run(ctx, id)
}

func (s *Service) CheckSchedule(ctx context.Context) (int, error) {
	sv := s.svc()
	if sv.Posts == nil {
		return 0, nil
	}
	if sv.Settings != nil {
		if v, err := sv.Settings.Get(ctx, contract.SettingSchedulerEnabled); err == nil && strings.EqualFold(strings.TrimSpace(v), "off") {
			return 0, nil
		}
	}
	now, count := store.Now(), 0
	posts, err := s.duePosts(ctx, sv.Posts, now)
	if err != nil {
		return 0, err
	}
	for _, p := range posts {
		if now-p.PublishAt > lateLimit.Milliseconds() {
			if _, told := missed.LoadOrStore(p.ID+" "+strconv.FormatInt(p.PublishAt, 10), true); !told {
				s.d.Log.Warn("scheduled post not published: its time passed more than a day ago, set a new time", "post", p.ID)
			}
			continue
		}
		at := strconv.FormatInt(p.PublishAt, 10)
		runs, refused := s.fire(ctx, contract.TriggerPublishTime, p.ID, map[string]string{"publish_at": at}, func(rec contract.Recipe) bool {
			return s.ranFor(ctx, rec.ID, p.ID, at)
		})
		count += len(runs)
		for _, why := range refused {
			s.d.Log.Warn("recipe not started", "trigger", contract.TriggerPublishTime, "post", p.ID, "why", why)
		}
	}
	return count, nil
}

const lateLimit = 24 * time.Hour

var missed sync.Map

func (s *Service) duePosts(ctx context.Context, store contract.Posts, now int64) ([]contract.Post, error) {
	f := contract.PostFilter{Status: "scheduled", Limit: 200}
	var due []contract.Post
	for {
		list, err := store.List(ctx, f)
		if err != nil {
			return nil, err
		}
		for _, p := range list {
			if p.PublishAt > 0 && p.PublishAt <= now {
				due = append(due, p)
			}
		}
		if len(list) < f.Limit {
			break
		}
		f.After = list[len(list)-1].ID
	}
	sort.Slice(due, func(i, j int) bool { return due[i].PublishAt < due[j].PublishAt })
	return due, nil
}

func (s *Service) ranFor(ctx context.Context, recipeID, postID, at string) bool {
	var n int
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE recipe_id = ? AND post_id = ? AND json_extract(trigger, '$.kind') = ? AND json_extract(trigger, '$.payload.publish_at') = ?`,
		recipeID, postID, contract.TriggerPublishTime, at).Scan(&n)
	return err != nil || n > 0
}

func (s *Service) Receive(ctx context.Context, hook contract.HookIn, event string, body []byte) {
	payload := flatten(body)
	var top map[string]json.RawMessage
	if json.Unmarshal(body, &top) == nil {
		if raw, ok := top["chain"]; ok {
			var list []string
			if json.Unmarshal(raw, &list) == nil {
				payload["chain"] = strings.Join(list, ",")
			}
		}
	}
	payload["hook_id"], payload["hook_name"], payload["hook_kind"], payload["event"] = hook.ID, hook.Name, hook.Kind, event
	s.arrived(ctx, hook.ID, event, payload)
	s.Fire(ctx, contract.TriggerHookReceived, s.knownPost(ctx, payload["post_id"]), payload)
}

func (s *Service) knownPost(ctx context.Context, id string) string {
	if p := s.post(ctx, id); p != nil {
		return p.ID
	}
	return ""
}
