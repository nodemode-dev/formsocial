package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) waitJobs(ctx context.Context, jobs []contract.Job) ([]contract.Job, error) {
	js := s.svc().Jobs
	if js == nil {
		return nil, missing("the job queue")
	}
	out := append([]contract.Job(nil), jobs...)
	for {
		left := 0
		for i, j := range out {
			if j.Status == "done" || j.Status == "failed" || j.Status == "cancelled" {
				continue
			}
			if cur, err := js.Get(context.Background(), j.ID); err == nil {
				out[i] = cur
			}
			if st := out[i].Status; st != "done" && st != "failed" && st != "cancelled" {
				left++
			}
		}
		if left == 0 {
			return out, nil
		}
		select {
		case <-ctx.Done():
			if s.closing.Load() {
				return out, ctx.Err()
			}
			for _, j := range out {
				if j.Status == "queued" || j.Status == "running" {
					_ = js.Cancel(context.Background(), j.ID)
				}
			}
			return out, ctx.Err()
		case <-time.After(jobPoll):
		}
	}
}

func (s *Service) stepRender(ctx context.Context, e *stepEnv) (map[string]any, error) {
	rd := s.svc().Rendering
	if rd == nil {
		return nil, missing("rendering")
	}
	if posts := s.svc().Posts; posts != nil {
		p, err := posts.Get(ctx, e.postID())
		if err != nil {
			return nil, err
		}
		clip := false
		for _, a := range p.Assets {
			clip = clip || (a.Kind == "video" && (a.Role == "" || a.Role == "clip"))
		}
		if !clip {
			return map[string]any{"jobs": 0, "rendered": 0, "job_ids": ""}, nil
		}
	}
	jobs, err := rd.RenderPost(ctx, e.postID())
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, say("There was nothing to render. Add a video clip to the post first.")
	}
	jobs, err = s.waitJobs(ctx, jobs)
	if err != nil {
		return nil, err
	}
	ids, done, why := []string{}, 0, ""
	for _, j := range jobs {
		ids = append(ids, j.ID)
		if j.Status == "done" {
			done++
		} else if why == "" {
			why = j.Error
		}
	}
	out := map[string]any{"jobs": len(jobs), "rendered": done, "job_ids": strings.Join(ids, ",")}
	if done < len(jobs) {
		return out, say("%d of %d sizes did not render: %s", len(jobs)-done, len(jobs), strings.TrimSpace(why))
	}
	return out, nil
}

func (s *Service) platformName(id string) string {
	if a := s.svc().Accounts; a != nil {
		for _, p := range a.Platforms() {
			if p.ID == id {
				return p.Name
			}
		}
	}
	if pub := s.svc().Publish; pub != nil {
		for _, c := range pub.Connectors() {
			if c.Platform == id && c.Name != "" {
				return c.Name
			}
		}
	}
	if id == "" {
		return "The platform"
	}
	return id
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Service) stepPublish(ctx context.Context, e *stepEnv) (map[string]any, error) {
	pub := s.svc().Publish
	if pub == nil {
		return nil, missing("publishing")
	}
	opt := contract.PublishOptions{AccountID: strings.TrimSpace(e.with["account_id"]), DryRun: truthy(e.with["dry_run"]), RunID: e.st.run.ID}
	want := splitList(e.with["platform"])
	if len(want) == 0 {
		want = splitList(e.with["platforms"])
	}
	all := len(want) == 0 || (len(want) == 1 && (want[0] == "all" || want[0] == "all it fits"))
	var jobs []contract.Job
	var results []outcome
	if all {
		js, err := pub.PublishPost(ctx, e.postID(), opt)
		if err != nil {
			return nil, err
		}
		jobs = js
	} else {
		ps := s.svc().Posts
		if ps == nil {
			return nil, missing("posts")
		}
		post, err := ps.Get(ctx, e.postID())
		if err != nil {
			return nil, err
		}
		for _, platform := range want {
			var variant *contract.Variant
			for i := range post.Variants {
				if post.Variants[i].Platform == platform {
					variant = &post.Variants[i]
					break
				}
			}
			if variant == nil {
				results = append(results, outcome{Platform: platform, State: contract.PublicationFailed, Error: fmt.Sprintf("This post has no %s version. Add one on the post page, then retry.", s.platformName(platform))})
				continue
			}
			j, err := pub.PublishVariant(ctx, variant.ID, opt)
			if err != nil {
				results = append(results, outcome{Platform: platform, State: contract.PublicationFailed, Error: err.Error()})
				continue
			}
			jobs = append(jobs, j)
		}
	}
	jobs, err := s.waitJobs(ctx, jobs)
	if err != nil {
		return nil, err
	}
	results = append(results, s.outcomes(ctx, pub, e.postID(), jobs)...)
	return s.summarise(results, opt.DryRun)
}

func (s *Service) outcomes(ctx context.Context, pub contract.Publishing, postID string, jobs []contract.Job) []outcome {
	byJob := map[string]contract.Publication{}
	if list, err := pub.Publications(ctx, postID); err == nil {
		for _, p := range list {
			if p.JobID != "" {
				byJob[p.JobID] = p
			}
		}
	}
	var out []outcome
	for _, j := range jobs {
		o := outcome{JobID: j.ID}
		if p, ok := byJob[j.ID]; ok {
			o.Platform, o.State, o.Note, o.Error, o.RemoteURL = p.Platform, p.State, p.Note, p.Error, p.RemoteURL
			if p.Handoff != nil {
				o.OpenURL = p.Handoff.OpenURL
			}
		} else {
			var p contract.Publication
			_ = json.Unmarshal([]byte(j.Result), &p)
			o.Platform, o.State, o.Note, o.Error, o.RemoteURL = p.Platform, p.State, p.Note, p.Error, p.RemoteURL
			if p.Handoff != nil {
				o.OpenURL = p.Handoff.OpenURL
			}
		}
		if j.Status != "done" {
			o.State = contract.PublicationFailed
			if o.Error == "" {
				o.Error = j.Error
			}
		}
		if o.State == "" {
			o.State = contract.PublicationPublished
		}
		out = append(out, o)
	}
	return out
}

func (s *Service) summarise(results []outcome, dry bool) (map[string]any, error) {
	count := map[string]int{}
	var names, notes, fails []string
	for _, o := range results {
		count[o.State]++
		names = append(names, o.Platform)
		if o.Note != "" {
			notes = append(notes, s.platformName(o.Platform)+": "+o.Note)
		}
		if o.State == contract.PublicationFailed {
			msg := strings.TrimSpace(o.Error)
			if msg == "" {
				msg = "it gave no reason."
			}
			fails = append(fails, s.platformName(o.Platform)+" failed: "+msg)
		}
	}
	if results == nil {
		results = []outcome{}
	}
	out := map[string]any{
		"published": count[contract.PublicationPublished], "handoff": count[contract.PublicationHandoff],
		"pending": count[contract.PublicationPending], "failed": count[contract.PublicationFailed],
		"platforms": strings.Join(names, ","), "notes": strings.Join(notes, "\n"), "dry_run": dry, "results": results,
	}
	if len(results) == 0 {
		return out, say("Nothing was published: the post has no platform versions that can be posted. Add a platform version first.")
	}
	if len(fails) > 0 {
		return out, say("%s", strings.Join(fails, " "))
	}
	return out, nil
}
