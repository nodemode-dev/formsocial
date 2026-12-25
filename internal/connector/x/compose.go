package x

import (
	"net/url"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const intentURL = "https://x.com/intent/tweet"

func escape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func intentLink(body, link string) string {
	var q []string
	if b := strings.TrimSpace(body); b != "" {
		q = append(q, "text="+escape(b))
	}
	if l := strings.TrimSpace(link); l != "" {
		q = append(q, "url="+escape(l))
	}
	if len(q) == 0 {
		return intentURL
	}
	return intentURL + "?" + strings.Join(q, "&")
}

func (c *Connector) compose(req contract.PublishRequest) contract.PublishResult {
	link := req.Variant.Link
	if strings.Contains(req.Variant.Body, strings.TrimSpace(link)) {
		link = ""
	}
	h := &contract.Handoff{
		OpenURL:  intentLink(req.Variant.Body, link),
		CopyText: postText(req.Variant),
	}
	steps := []string{"Open the link. X opens a new post with the text filled in. Check that you are signed in as the right account."}
	if req.Asset != nil {
		h.AssetID = req.Asset.ID
		name := req.Asset.Name
		if name == "" {
			name = "the post's file"
		}
		steps = append(steps, "Download "+name+" from FormSocial, then press the picture button in the X post box and choose that file. X cannot receive the file through the link.")
	}
	steps = append(steps,
		"If the text is missing or cut short, paste the copied text into the post box.",
		"Press Post on X, then come back and mark this post as published.")
	h.Steps = strings.Join(steps, " ")
	note := "Ready to post on X by hand. Nothing was sent to X."
	if req.DryRun {
		note = "Dry run. " + note
	}
	return contract.PublishResult{State: contract.PublicationHandoff, Note: note, Handoff: h}
}
