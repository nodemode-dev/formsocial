package tiktok

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const uploadURL = "https://www.tiktok.com/upload"

type connector struct{}

func New() contract.Connector { return connector{} }

func (connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:   "tiktok",
		Name:       "TikTok",
		Mode:       "hand-off only",
		Aspects:    []string{"9x16"},
		Media:      []string{"video"},
		NeedsMedia: true,
		Fields:     []contract.CredentialField{},
		Setup: "FormSocial does not post to TikTok for you. TikTok keeps every post from an app it has not audited private, and its audit rules do not accept a tool that only uploads to accounts your own team manages. " +
			"Instead FormSocial prepares the caption and the video, and you post it by hand on TikTok's own upload page.",
		Unverified: []string{
			"The upload page address https://www.tiktok.com/upload could not be confirmed from a TikTok page that the tools here may read.",
			"Whether TikTok's draft (inbox) upload flow is allowed for an internal tool is not confirmed, so it is not used.",
		},
	}
}

func (connector) Check(_ context.Context, account contract.Account, _ map[string]string, _ *http.Client) (string, map[string]string, error) {
	handle := strings.TrimSpace(account.Handle)
	if handle == "" {
		return "", nil, errors.New("TikTok needs the account name. Add the handle, for example @nodemode_ai, and check again.")
	}
	return handle, nil, nil
}

func (connector) Publish(_ context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	a := req.Asset
	if a == nil || a.Kind != "video" || a.Aspect != "9x16" {
		return contract.PublishResult{}, errors.New("TikTok needs a 9x16 video and this post has none. Render the 9x16 video, then publish again.")
	}
	caption := strings.TrimSpace(req.Variant.Body)
	link := strings.TrimSpace(req.Variant.Link)
	if link != "" && !strings.Contains(caption, link) {
		if caption != "" {
			caption += "\n\n"
		}
		caption += link
	}
	steps := []string{
		"1. Download the 9x16 video from FormSocial to your computer.",
		"2. Open TikTok's upload page in your browser and sign in to the account.",
		"3. Attach the video you downloaded.",
		"4. Paste the caption you copied from FormSocial.",
		"5. Post it on TikTok.",
		"6. Copy the address of the new TikTok post and paste it back into FormSocial to mark this post as published.",
	}
	if link != "" {
		steps[3] = "4. Paste the caption you copied from FormSocial. The link is on its own line, but links in TikTok captions are not clickable."
	}
	return contract.PublishResult{
		State: contract.PublicationHandoff,
		Note:  "TikTok posts are made by hand. Follow the steps to finish.",
		Handoff: &contract.Handoff{
			OpenURL:  uploadURL,
			CopyText: caption,
			AssetID:  a.ID,
			Steps:    strings.Join(steps, "\n"),
		},
	}, nil
}
