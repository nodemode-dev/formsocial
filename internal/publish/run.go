package publish

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func (s *Service) credential(ctx context.Context, info contract.ConnectorInfo, a contract.Account) (map[string]string, error) {
	cred, err := s.d.Services.Accounts.Credential(ctx, a.ID)
	var f *httpx.Failure
	if errors.As(err, &f) && f.Code == "no_credential" {
		if len(info.Fields) == 0 {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("the %s account %s has no sign-in details yet. Add them under Accounts, then try again.", info.Name, handleOf(a))
	}
	if err != nil {
		return nil, err
	}
	return cred, nil
}

func (s *Service) linkFor(asset *contract.Asset, name string) func(context.Context, int) (string, error) {
	return func(ctx context.Context, ttl int) (string, error) {
		if asset == nil {
			return "", fmt.Errorf("there is no file to give %s for this post.", name)
		}
		l := s.d.Services.Links
		if l == nil || !l.Available() {
			return "", fmt.Errorf("%s fetches the file from a public web address and FormSocial has none. Set FORMSOCIAL_PUBLIC_URL to the https address of this server, restart it, then publish again.", name)
		}
		if ttl <= 0 {
			ttl = linkTTL
		}
		return l.Create(ctx, asset.ID, ttl)
	}
}

func validState(st string) bool {
	switch st {
	case contract.PublicationPublished, contract.PublicationPending, contract.PublicationHandoff, contract.PublicationFailed:
		return true
	}
	return false
}

func (s *Service) run(ctx context.Context, pub *contract.Publication, in payload, report func(float64, string)) (string, error) {
	post, v, err := s.loadVariant(ctx, in.VariantID)
	if err != nil {
		return "", err
	}
	p, err := s.prepare(ctx, post, v, contract.PublishOptions{AccountID: in.AccountID, AssetID: in.AssetID, DryRun: in.AskedDryRun})
	if err != nil {
		return "", err
	}
	if err := p.first(); err != nil {
		return "", err
	}
	name := p.Info.Name
	if name == "" {
		name = s.platformName(v.Platform)
	}
	acct := *p.Account
	pub.AccountID = acct.ID
	cred, err := s.credential(ctx, p.Info, acct)
	if err != nil {
		return "", err
	}
	req := contract.PublishRequest{Post: post, Variant: v, Account: acct, Credential: cred, DryRun: in.DryRun, HTTP: s.client()}
	if a := p.Choice.Asset; a != nil {
		path, err := s.d.Services.Media.Path(ctx, a.ID)
		if err != nil {
			return "", err
		}
		req.Asset, req.AssetPath = a, path
		pub.AssetID = a.ID
	}
	req.PublicLink = s.linkFor(req.Asset, name)
	if in.DryRun {
		report(0.3, "Trying it out with "+name+" without posting")
	} else {
		report(0.3, "Posting to "+name)
	}
	res, cerr := p.Conn.Publish(ctx, req)
	bg := context.WithoutCancel(ctx)
	if res.Credential != nil {
		if err := s.d.Services.Accounts.SetCredential(bg, acct.ID, res.Credential); err != nil {
			s.d.Log.Warn("could not store a refreshed credential", "account", acct.ID, "err", err)
		}
	}
	if cerr != nil {
		if isAuthFailure(cerr) {
			if _, err := s.d.Services.Accounts.SetState(bg, acct.ID, "expired"); err != nil {
				s.d.Log.Warn("could not mark the account expired", "account", acct.ID, "err", err)
			}
			return "", fmt.Errorf("%s The %s account %s is now marked expired. Connect it again under Accounts, then publish again.", strings.TrimSpace(cerr.Error()), name, handleOf(acct))
		}
		return "", cerr
	}
	if res.State == "" {
		res.State = contract.PublicationPublished
	}
	if !validState(res.State) {
		return "", fmt.Errorf("%s answered in a way FormSocial does not understand (%q). Check the account on %s before trying again.", name, res.State, name)
	}
	pub.State, pub.RemoteID, pub.RemoteURL, pub.Note, pub.Handoff = res.State, res.RemoteID, res.RemoteURL, res.Note, res.Handoff
	if res.State == contract.PublicationFailed {
		if res.Note != "" {
			return "", errors.New(res.Note)
		}
		return "", fmt.Errorf("%s refused the post. Check the text and the file, then publish again.", name)
	}
	if in.DryRun {
		if pub.Note == "" {
			pub.Note = "This was a dry run. Nothing was posted."
		}
		return "Dry run finished. Nothing was posted to " + name + ".", nil
	}
	if res.State == contract.PublicationPublished {
		report(0.9, "Saving the result")
		if err := s.markVariant(bg, v.ID, res); err != nil {
			pub.Note = joinNote(pub.Note, "It was posted, but FormSocial could not mark the platform text as published: "+err.Error())
		}
	}
	switch res.State {
	case contract.PublicationHandoff:
		return "Ready to post by hand on " + name + ".", nil
	case contract.PublicationPending:
		return name + " has the post and is still working on it.", nil
	}
	return "Posted to " + name + ".", nil
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}

func (s *Service) markVariant(ctx context.Context, variantID string, res contract.PublishResult) error {
	var last error
	for range 3 {
		_, v, err := s.loadVariant(ctx, variantID)
		if err != nil {
			return err
		}
		v.Status = "published"
		v.RemoteID = res.RemoteID
		v.RemoteURL = res.RemoteURL
		v.PublishedAt = store.Now()
		_, err = s.d.Services.Posts.SaveVariant(ctx, v)
		var f *httpx.Failure
		if errors.As(err, &f) && f.Status == http.StatusConflict && f.Code == "stale" {
			last = err
			continue
		}
		return err
	}
	return last
}
