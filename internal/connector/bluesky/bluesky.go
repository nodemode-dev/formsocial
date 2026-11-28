package bluesky

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type connector struct{}

func New() contract.Connector { return connector{} }

func (connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:   "bluesky",
		Name:       "Bluesky",
		Mode:       "api",
		Aspects:    []string{"4x5", "9x16", "16x9"},
		Media:      []string{"image", "video"},
		NeedsMedia: false,
		Fields: []contract.CredentialField{
			{Name: "identifier", Label: "Handle or email", Help: "The Bluesky handle (for example name.bsky.social) or the account email.", Secret: false},
			{Name: "app_password", Label: "App password", Help: "Make one in Bluesky under Settings, Privacy and security, App passwords. Do not use the main password.", Secret: true},
			{Name: "access_jwt", Label: "Access token", Help: "Filled in by FormSocial.", Secret: true, Filled: "connector"},
			{Name: "refresh_jwt", Label: "Refresh token", Help: "Filled in by FormSocial.", Secret: true, Filled: "connector"},
			{Name: "did", Label: "Account id", Help: "Filled in by FormSocial.", Secret: false, Filled: "connector"},
		},
		Setup: "Sign in with an app password, not the main password. The optional account setting service names a different Bluesky host; the default is " + defaultService + ".",
		Unverified: []string{
			"Facet feature type names app.bsky.richtext.facet#link and #tag follow the lexicon definition names; the main facet shape (index, features) was not shown on a fetched page.",
			"How an expired access token is reported on a post call (status and error name) was not confirmed; 401 or ExpiredToken both trigger a refresh.",
			"The error body returned when a video was already processed (already_exists) was not shown; the connector looks for a blob at the top level and under jobStatus.",
			"The service host default https://bsky.social comes from the SDK example on the creating-a-post page.",
			"Text length uses an approximate grapheme count, not a full Unicode segmentation.",
			"Nothing was run against the real Bluesky.",
		},
	}
}

func finish(s *session) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"access_jwt", "refresh_jwt", "did", "handle", "pds_host"} {
		if s.cred[k] != "" {
			out[k] = s.cred[k]
		}
	}
	return out
}

func (connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	s := newSession(account.Meta, credential, client)
	if err := s.refresh(ctx); err != nil {
		return "", nil, plain(err)
	}
	return s.cred["handle"], finish(s), nil
}

func (connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	text := compose(req.Variant.Body, req.Variant.Link)
	if text == "" && req.Asset == nil {
		return contract.PublishResult{}, errors.New("Bluesky has nothing to post. Write the text or attach a picture or video, then publish again.")
	}
	if n := graphemes(text); n > graphemeLimit {
		return contract.PublishResult{}, errors.New("Bluesky allows 300 characters and this text is about " + itoa(n) + " (counted approximately). Shorten it and publish again.")
	}
	if len(text) > byteLimit {
		return contract.PublishResult{}, errors.New("Bluesky refused the text: it is too long in bytes. Shorten it and publish again.")
	}
	s := newSession(req.Account.Meta, req.Credential, req.HTTP)
	if req.DryRun {
		if err := s.refresh(ctx); err != nil {
			return contract.PublishResult{}, plain(err)
		}
		return contract.PublishResult{State: contract.PublicationPublished, Note: "Dry run: signed in to Bluesky as @" + s.cred["handle"] + " and posted nothing.", Credential: finish(s)}, nil
	}
	if err := s.ensure(ctx); err != nil {
		return contract.PublishResult{}, plain(err)
	}
	record := map[string]any{
		"$type":     "app.bsky.feed.post",
		"text":      text,
		"createdAt": nowUTC(),
		"langs":     []string{"en"},
	}
	if f := buildFacets(text); len(f) > 0 {
		record["facets"] = f
	}
	note := ""
	if a := req.Asset; a != nil {
		embed, err := attach(ctx, s, req)
		switch {
		case errors.Is(err, errNoPDS):
			note = "The video was not attached: Bluesky did not tell FormSocial which server holds the account, which video upload needs. The text was posted without it."
		case err != nil:
			return contract.PublishResult{}, plain(err)
		default:
			record["embed"] = embed
		}
	}
	var created struct {
		URI string `json:"uri"`
		CID string `json:"cid"`
	}
	err := s.authed(ctx, "POST", s.base+"/xrpc/com.atproto.repo.createRecord", "application/json", jsonBody(map[string]any{
		"repo": s.cred["did"], "collection": "app.bsky.feed.post", "record": record,
	}), &created)
	if err != nil {
		return contract.PublishResult{}, plain(err)
	}
	rkey := created.URI[strings.LastIndex(created.URI, "/")+1:]
	return contract.PublishResult{
		State:      contract.PublicationPublished,
		RemoteID:   created.URI,
		RemoteURL:  "https://bsky.app/profile/" + s.cred["handle"] + "/post/" + rkey,
		Note:       note,
		Credential: finish(s),
	}, nil
}
