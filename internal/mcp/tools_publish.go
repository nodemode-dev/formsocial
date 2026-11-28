package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) publishing() (contract.Publishing, error) {
	if v := s.d.Services.Publish; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) linkSvc() (contract.Links, error) {
	if v := s.d.Services.Links; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func init() {
	toolGroup(4, (*Service).registerPublishRead)
	toolGroup(5, (*Service).registerPublishWrite)
}

func (s *Service) registerPublishRead() {
	s.add(&Tool{Name: "connectors_list", Title: "List publishing connectors", ReadOnly: true,
		Description: "Each platform's connector: how it posts (mode), which video shapes it takes (aspects), whether it needs media, whether it needs a public address for FormSocial, the credential fields to fill, its setup text and any facts not yet confirmed against the real platform. Use it to explain what a platform needs before publishing.",
		Handler:     s.connectorsList})
	s.add(&Tool{Name: "publish_plan", Title: "Plan a publish", ReadOnly: true,
		Description: "For one post, the same plan the Publish screen shows: per variant the connector, the account that would be used, the asset that would go with it, the character count against the limit, ready (true only when it would go out now) and every problem that would stop it in words. Changes nothing and posts nothing. Use it before publish_post.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.publishPlan})
	s.add(&Tool{Name: "publications_list", Title: "List publications", ReadOnly: true,
		Description: "The publish attempts of one post, newest first: platform, account, state (pending, published, handoff, failed), whether it was a dry run, the remote link, any error and the job. Use it to see what was really posted.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.publicationsList})
	s.add(&Tool{Name: "publication_get", Title: "Read a publication", ReadOnly: true,
		Description: "One publish attempt with its state, remote id and link, note, error and, for platforms that cannot be posted to directly, the hand-off steps and text to copy.",
		Props:       map[string]any{"id": str("Publication id")}, Required: []string{"id"}, Handler: s.publicationGet})
	s.add(&Tool{Name: "links_status", Title: "Public address status", ReadOnly: true,
		Description: "Whether FormSocial has a public address set. Some platforms fetch the video from FormSocial, so they can only be published to when this is true.",
		Handler:     s.linksStatus})
}

func (s *Service) registerPublishWrite() {
	s.add(&Tool{Name: "publish_variant", Title: "Publish one platform text", Idempotent: false,
		Description: "Starts a job that publishes one variant. Unless dry_run is false this is a DRY RUN: nothing is posted and the job only checks what would be sent. dry_run defaults to true when left out, so set dry_run to false only when the person has asked for a real post. With dry_run false it posts publicly to a real account and cannot be undone from here. Optionally choose the account and the asset; otherwise the connected account and the best asset are used. Returns the job; use job_wait, then publication_get.",
		Props: map[string]any{
			"variant_id": str("Variant id from post_get"), "account_id": str("Account id from accounts_list; default the connected account for the platform"),
			"asset_id": str("Asset id to publish with; default the best match for the platform"),
			"dry_run":  boolp("Default true. false posts for real, only when the person asked for it"),
		}, Required: []string{"variant_id"}, Handler: s.publishVariant})
	s.add(&Tool{Name: "publish_post", Title: "Publish every platform text of a post", Idempotent: false,
		Description: "Starts one job per variant of a post. Unless dry_run is false this is a DRY RUN: nothing is posted. dry_run defaults to true when left out, so set it to false only when the person has asked for a real post. With dry_run false it posts publicly to real accounts on every platform of the post and cannot be undone from here. Run publish_plan first. Returns the jobs.",
		Props: map[string]any{
			"post_id": str("Post id"), "dry_run": boolp("Default true. false posts for real, only when the person asked for it"),
		}, Required: []string{"post_id"}, Handler: s.publishPost})
	s.add(&Tool{Name: "account_check", Title: "Check a connected account", Owner: true, Idempotent: true,
		Description: "Owner only. Asks the platform whether the saved credentials for an account still work, and updates the account's state and handle. Use it after the person changes a key or when a publish says the account was refused. Returns the account.",
		Props:       map[string]any{"account_id": str("Account id from accounts_list")}, Required: []string{"account_id"}, Handler: s.accountCheck})
}

func (s *Service) connectorsList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	list := svc.Connectors()
	return map[string]any{"connectors": orEmpty(list)}, plural(len(list), "connector", "connectors") + ".", nil
}

func (s *Service) publishPlan(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	pub, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	planner, ok := pub.(interface {
		Plan(context.Context, string) (any, error)
	})
	if !ok {
		return nil, "", errMissing
	}
	out, err := planner.Plan(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	var shape struct {
		Variants []struct {
			Ready    bool     `json:"ready"`
			Problems []string `json:"problems"`
		} `json:"variants"`
	}
	if raw, merr := json.Marshal(out); merr == nil {
		_ = json.Unmarshal(raw, &shape)
	}
	ready, problems := 0, 0
	for _, v := range shape.Variants {
		problems += len(v.Problems)
		if v.Ready {
			ready++
		}
	}
	sum := plural(len(shape.Variants), "variant", "variants") + " planned, " + fmt.Sprintf("%d ready to publish, ", ready) + plural(problems, "problem", "problems") + ". Nothing was posted."
	return out, sum, nil
}

func (s *Service) publicationsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Publications(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"publications": orEmpty(list)}, plural(len(list), "publication", "publications") + ".", nil
}

func (s *Service) publicationGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the publication id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	p, err := svc.Publication(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"publication": p}, fmt.Sprintf("Publication %s on %s is %s.", p.ID, p.Platform, p.State), nil
}

func (s *Service) linksStatus(_ context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.linkSvc()
	if err != nil {
		return nil, "", err
	}
	ok := svc.Available()
	sum := "A public address is set."
	if !ok {
		sum = "No public address is set, so platforms that fetch media from FormSocial cannot be published to."
	}
	return map[string]any{"available": ok}, sum, nil
}

type publishArgs struct {
	VariantID string `json:"variant_id"`
	PostID    string `json:"post_id"`
	AccountID string `json:"account_id"`
	AssetID   string `json:"asset_id"`
	DryRun    *bool  `json:"dry_run"`
}

func (a publishArgs) options() contract.PublishOptions {
	return contract.PublishOptions{AccountID: a.AccountID, AssetID: a.AssetID, DryRun: a.DryRun == nil || *a.DryRun}
}

func dryLine(dry bool) string {
	if dry {
		return "This was a dry run: nothing was posted. Pass dry_run false, only if the person asked for a real post."
	}
	return "This is a real post to a public account."
}

func (s *Service) publishVariant(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in publishArgs
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the variant id", in.VariantID); err != nil {
		return nil, "", err
	}
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	opt := in.options()
	j, err := svc.PublishVariant(ctx, in.VariantID, opt)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"job": j, "dry_run": opt.DryRun}, jobLine(j) + " " + dryLine(opt.DryRun), nil
}

func (s *Service) publishPost(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in publishArgs
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	opt := in.options()
	jobs, err := svc.PublishPost(ctx, in.PostID, opt)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"jobs": orEmpty(jobs), "dry_run": opt.DryRun}, "Started " + plural(len(jobs), "job", "jobs") + ". Call job_wait on each. " + dryLine(opt.DryRun), nil
}

func (s *Service) accountCheck(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		AccountID string `json:"account_id"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the account id", in.AccountID); err != nil {
		return nil, "", err
	}
	svc, err := s.publishing()
	if err != nil {
		return nil, "", err
	}
	a, err := svc.CheckAccount(ctx, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"account": a}, fmt.Sprintf("Account %s on %s is %s.", a.Handle, a.Platform, a.State), nil
}
