package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type payload struct {
	PublicationID string `json:"publication_id"`
	VariantID     string `json:"variant_id"`
	PostID        string `json:"post_id"`
	AccountID     string `json:"account_id"`
	AssetID       string `json:"asset_id"`
	AskedDryRun   bool   `json:"asked_dry_run"`
	DryRun        bool   `json:"dry_run"`
	RunID         string `json:"run_id"`
}

func (s *Service) dryRun(ctx context.Context, opt contract.PublishOptions) bool {
	return opt.DryRun || s.setting(ctx, contract.SettingPublishDryRun) == "on"
}

func (s *Service) PublishVariant(ctx context.Context, variantID string, opt contract.PublishOptions) (contract.Job, error) {
	if err := s.mayPublish(ctx); err != nil {
		return contract.Job{}, err
	}
	post, v, err := s.loadVariant(ctx, variantID)
	if err != nil {
		return contract.Job{}, err
	}
	return s.enqueue(ctx, post, v, opt)
}

func (s *Service) enqueue(ctx context.Context, post contract.Post, v contract.Variant, opt contract.PublishOptions) (contract.Job, error) {
	if s.d.Services.Jobs == nil {
		return contract.Job{}, httpx.Fail(http.StatusServiceUnavailable, "not_ready", "the job queue is not running")
	}
	p, err := s.prepare(ctx, post, v, opt)
	if err != nil {
		return contract.Job{}, err
	}
	if err := p.first(); err != nil {
		return contract.Job{}, err
	}
	dry := s.dryRun(ctx, opt)
	if !dry {
		if live, err := s.busy(ctx, v.ID); err != nil {
			return contract.Job{}, err
		} else if live != "" {
			return contract.Job{}, s.busyError(v.Platform, live)
		}
	}
	pub := contract.Publication{ID: store.NewID(), PostID: post.ID, VariantID: v.ID, AccountID: p.Account.ID, Platform: v.Platform, DryRun: dry, RunID: opt.RunID, CreatedAt: store.Now()}
	if p.Choice.Asset != nil {
		pub.AssetID = p.Choice.Asset.ID
	}
	if pr := contract.PrincipalFrom(ctx); pr != nil {
		pub.CreatedBy = pr.UserID
	}
	if err := s.insertPub(ctx, pub); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: publications.variant_id") {
			return contract.Job{}, s.busyError(v.Platform, "queued")
		}
		return contract.Job{}, err
	}
	job, err := s.d.Services.Jobs.Enqueue(ctx, JobKind, payload{PublicationID: pub.ID, VariantID: v.ID, PostID: post.ID, AccountID: pub.AccountID, AssetID: pub.AssetID, AskedDryRun: opt.DryRun, DryRun: dry, RunID: opt.RunID})
	if err != nil {
		pub.State, pub.Error = contract.PublicationFailed, "It could not be queued: "+err.Error()
		_, _ = s.finishPub(context.WithoutCancel(ctx), pub)
		return contract.Job{}, err
	}
	_ = s.setJob(ctx, pub.ID, job.ID)
	if fresh, err := s.Publication(ctx, pub.ID); err == nil {
		s.tell(fresh)
	}
	return job, nil
}

func (s *Service) PublishPost(ctx context.Context, postID string, opt contract.PublishOptions) ([]contract.Job, error) {
	jobs, _, err := s.publishPost(ctx, postID, opt)
	return jobs, err
}

func (s *Service) publishPost(ctx context.Context, postID string, opt contract.PublishOptions) ([]contract.Job, []string, error) {
	if err := s.mayPublish(ctx); err != nil {
		return nil, nil, err
	}
	posts, _, err := s.services()
	if err != nil {
		return nil, nil, err
	}
	post, err := posts.Get(ctx, postID)
	if err != nil {
		return nil, nil, err
	}
	jobs := []contract.Job{}
	var problems []string
	for _, v := range post.Variants {
		if v.Status != "ready" {
			continue
		}
		what := s.platformName(v.Platform)
		if v.Label != "" {
			what += " (" + v.Label + ")"
		}
		if _, ok := s.Connector(v.Platform); !ok {
			problems = append(problems, what+": FormSocial cannot post there yet, so post it by hand.")
			continue
		}
		one := opt
		if one.AccountID != "" {
			if a, err := s.d.Services.Accounts.Get(ctx, one.AccountID); err != nil || a.Platform != v.Platform {
				one.AccountID = ""
			}
		}
		one.AssetID = ""
		j, err := s.enqueue(ctx, post, v, one)
		if err != nil {
			var f *httpx.Failure
			if errors.As(err, &f) {
				problems = append(problems, what+": "+f.Message)
				continue
			}
			return jobs, problems, err
		}
		jobs = append(jobs, j)
	}
	if len(jobs) == 0 {
		if len(problems) > 0 {
			return jobs, problems, httpx.Fail(http.StatusConflict, "nothing_published", "Nothing could be published. "+strings.Join(problems, " "))
		}
		return jobs, problems, httpx.Fail(http.StatusConflict, "nothing_to_publish", "This post has no draft or ready platform text that FormSocial can post. Add one, or post by hand.")
	}
	if problems == nil {
		problems = []string{}
	}
	return jobs, problems, nil
}

func (s *Service) tell(p contract.Publication) {
	if ev := s.d.Services.Events; ev != nil {
		ev.Publish(contract.TopicPublication, p)
	}
}

func (s *Service) handle(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var in payload
	if err := json.Unmarshal([]byte(job.Payload), &in); err != nil {
		return nil, fmt.Errorf("the publish job has a payload it cannot read: %w", err)
	}
	pub, err := s.Publication(context.WithoutCancel(ctx), in.PublicationID)
	if err != nil {
		return nil, err
	}
	_ = s.markRunning(ctx, pub.ID, job.ID)
	if fresh, err := s.Publication(ctx, pub.ID); err == nil {
		s.tell(fresh)
	}
	report(0.1, "Checking the post")
	out, err := s.run(ctx, &pub, in, report)
	bg := context.WithoutCancel(ctx)
	if err != nil {
		pub.State = contract.PublicationFailed
		pub.Error = err.Error()
	}
	saved, serr := s.finishPub(bg, pub)
	if serr != nil {
		return nil, serr
	}
	s.tell(saved)
	if hk := s.d.Services.Hooks; hk != nil && !saved.DryRun {
		if saved.State == contract.PublicationFailed {
			hk.Emit(bg, contract.EventPublicationFailed, saved)
		} else {
			hk.Emit(bg, contract.EventPublicationDone, saved)
		}
	}
	if err != nil {
		return nil, err
	}
	report(1, out)
	return saved, nil
}
