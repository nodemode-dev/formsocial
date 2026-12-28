package x

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

var (
	_ contract.Connector      = (*Connector)(nil)
	_ contract.OAuthConnector = (*Connector)(nil)
)

func New() contract.Connector { return newConnector() }

func (c *Connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	if mode(account) == modeCompose {
		return handleOf(account), nil, nil
	}
	s := c.session(credential, client)
	user, err := s.me(ctx)
	if err != nil {
		return "", s.updated(), err
	}
	return user, s.updated(), nil
}

func (c *Connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	if mode(req.Account) == modeCompose {
		return c.compose(req), nil
	}
	return c.publishAPI(ctx, req)
}

func (s *session) me(ctx context.Context) (string, error) {
	resp, raw, err := s.do(ctx, http.MethodGet, s.c.apiBase+"/2/users/me", nil)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", s.c.apiError("reading the signed-in account", resp, raw)
	}
	var out struct {
		Data struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Data.Username == "" {
		return "", errors.New("X answered without the account's handle. Press Connect on the X account and try again.")
	}
	return out.Data.Username, nil
}

func (c *Connector) publishAPI(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	s := c.session(req.Credential, req.HTTP)
	fail := func(err error) (contract.PublishResult, error) {
		return contract.PublishResult{State: contract.PublicationFailed, Note: err.Error(), Credential: s.updated()}, err
	}
	text := postText(req.Variant)
	hasMedia := req.Asset != nil && req.AssetPath != ""
	if text == "" && !hasMedia {
		return fail(errors.New("The X post has no text and no file. Write the post text, then publish again."))
	}
	handle, err := s.me(ctx)
	if err != nil {
		return fail(err)
	}
	if want := handleOf(req.Account); want != "" && !strings.EqualFold(want, handle) {
		return fail(fmt.Errorf("X is signed in as @%s, but this account is @%s. Press Connect and sign in to X as @%s.", handle, want, want))
	}
	if req.DryRun {
		return contract.PublishResult{
			State:      contract.PublicationPublished,
			Note:       c.dryNote(handle, text, req),
			Credential: s.updated(),
		}, nil
	}
	body := map[string]any{}
	if text != "" {
		body["text"] = text
	}
	if hasMedia {
		id, err := s.upload(ctx, req.Asset, req.AssetPath)
		if err != nil {
			return fail(err)
		}
		body["media"] = map[string]any{"media_ids": []string{id}}
	}
	resp, raw, err := s.do(ctx, http.MethodPost, c.apiBase+"/2/tweets", jsonBody(body))
	if contract.IsUnanswered(err) {
		return fail(contract.LostPost("X", "did not answer after the post was sent"))
	}
	if err != nil {
		return fail(err)
	}
	var out struct {
		Data struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode >= 500 {
		return fail(contract.LostPost("X", fmt.Sprintf("answered with status %d after the post was sent", resp.StatusCode)))
	}
	if resp.StatusCode/100 == 2 && out.Data.ID == "" {
		return fail(contract.LostPost("X", "took the post but its answer could not be read"))
	}
	if resp.StatusCode/100 != 2 {
		return fail(c.apiError("creating the post", resp, raw))
	}
	return contract.PublishResult{
		State:      contract.PublicationPublished,
		RemoteID:   out.Data.ID,
		RemoteURL:  "https://x.com/" + handle + "/status/" + out.Data.ID,
		Note:       "Posted on X as @" + handle + ".",
		Credential: s.updated(),
	}, nil
}

func (c *Connector) dryNote(handle, text string, req contract.PublishRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Dry run: nothing was sent to X. Signed in as @%s. It would have posted: %q", handle, text)
	if req.Asset != nil && req.AssetPath != "" {
		name := req.Asset.Name
		if name == "" {
			name = req.Asset.ID
		}
		size := req.Asset.Bytes
		if st, err := os.Stat(req.AssetPath); err == nil {
			size = st.Size()
		}
		mt := mediaType(req.Asset, req.AssetPath)
		parts := (size + c.chunkSize - 1) / c.chunkSize
		unit := "parts"
		if parts == 1 {
			unit = "part"
		}
		fmt.Fprintf(&b, " with the %s %s (%s, %d bytes, sent in %d %s)", kindWord(mt), name, mt, size, parts, unit)
	}
	if strings.TrimSpace(req.Variant.Link) != "" {
		b.WriteString(". The post has a link, which X prices higher than a plain post")
	}
	b.WriteString(".")
	return b.String()
}
