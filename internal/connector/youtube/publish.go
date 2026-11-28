package youtube

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	if req.Asset == nil || req.AssetPath == "" || !isVideo(req.Asset) {
		return contract.PublishResult{}, errors.New("YouTube only takes videos, and this post has no video for it. Add a 9:16 or 16:9 video to the post and publish again.")
	}
	meta, privacyNote, err := buildMeta(req)
	if err != nil {
		return contract.PublishResult{}, err
	}
	file, err := os.Open(req.AssetPath)
	if err != nil {
		return contract.PublishResult{}, errors.New("FormSocial could not open the video file for YouTube. Check that the video still exists in the post's media and publish again.")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return contract.PublishResult{}, errors.New("The video file for YouTube is empty or unreadable. Upload the video again and publish again.")
	}
	t := newTokens(req.Credential, req.HTTP)
	handle, err := t.channel(ctx)
	if err != nil {
		return contract.PublishResult{Credential: t.updated()}, err
	}
	if req.DryRun {
		return contract.PublishResult{
			State:      contract.PublicationPublished,
			Note:       fmt.Sprintf("Dry run: signed in to YouTube as %s and the channel answered. Nothing was uploaded. The video would go up as %s with the title %q.", handle, meta.Status.PrivacyStatus, meta.Snippet.Title),
			Credential: t.updated(),
		}, nil
	}
	id, err := t.upload(ctx, file, info.Size(), mimeOf(req.Asset), meta)
	if err != nil {
		return contract.PublishResult{Credential: t.updated()}, err
	}
	short := isShort(req.Asset)
	link := watchPrefix + id
	kind := "video"
	if short {
		link = shortsPrefix + id
		kind = "Short"
	}
	note := fmt.Sprintf("Uploaded to YouTube as a %s on %s, %s. YouTube may take a few minutes to process it.", kind, handle, meta.Status.PrivacyStatus)
	if privacyNote != "" {
		note += " " + privacyNote
	}
	return contract.PublishResult{
		State:      contract.PublicationPublished,
		RemoteID:   id,
		RemoteURL:  link,
		Note:       note,
		Credential: t.updated(),
	}, nil
}

func buildMeta(req contract.PublishRequest) (videoResource, string, error) {
	title := strings.TrimSpace(req.Variant.Label)
	if title == "" {
		title = strings.TrimSpace(req.Post.Title)
	}
	title = strings.Join(strings.Fields(strings.NewReplacer("<", "", ">", "").Replace(title)), " ")
	title = cutRunes(title, titleLimit)
	if title == "" {
		return videoResource{}, "", errors.New("YouTube needs a title. Give the post a title, or set a label on its YouTube text, and publish again.")
	}
	body := strings.TrimSpace(req.Variant.Body)
	if link := strings.TrimSpace(req.Variant.Link); link != "" {
		if body != "" {
			body += "\n"
		}
		body += link
	}
	privacy := strings.ToLower(strings.TrimSpace(req.Account.Meta[metaPrivacy]))
	note := ""
	switch privacy {
	case "public", "unlisted", "private":
	case "":
		privacy = defaultPrivacy
		note = "It was uploaded as private because the YouTube account has no privacy setting. Make it public in YouTube Studio, or set privacy to public or unlisted on the account."
	default:
		return videoResource{}, "", fmt.Errorf("The YouTube account's privacy setting %q is not one YouTube knows. Set it to public, unlisted or private and publish again.", privacy)
	}
	category := strings.TrimSpace(req.Account.Meta[metaCategoryID])
	if category != "" {
		if _, err := strconv.Atoi(category); err != nil {
			return videoResource{}, "", errors.New("The YouTube account's category_id must be a number, such as 22. Fix it or clear it and publish again.")
		}
	}
	return videoResource{
		Snippet: videoSnippet{Title: title, Description: cutBytes(body, descLimit), CategoryID: category},
		Status:  videoStatus{PrivacyStatus: privacy, SelfDeclaredMadeForKids: false},
	}, note, nil
}

func isVideo(a *contract.Asset) bool {
	return a.Kind == "video" || strings.HasPrefix(strings.ToLower(a.Mime), "video/")
}

func mimeOf(a *contract.Asset) string {
	if m := strings.ToLower(strings.TrimSpace(a.Mime)); strings.HasPrefix(m, "video/") {
		return m
	}
	return "application/octet-stream"
}

func isShort(a *contract.Asset) bool {
	if a.DurationMS <= 0 || a.DurationMS > shortsMaxMS {
		return false
	}
	w, h := a.Width, a.Height
	if w <= 0 || h <= 0 {
		w, h = aspectParts(a.Aspect)
	}
	return w > 0 && h > 0 && w <= h
}

func aspectParts(s string) (int, int) {
	s = strings.NewReplacer(":", "x", "/", "x").Replace(strings.ToLower(strings.TrimSpace(s)))
	a, b, ok := strings.Cut(s, "x")
	if !ok {
		return 0, 0
	}
	w, err1 := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil {
		return 0, 0
	}
	return w, h
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n]))
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	end := n
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return strings.TrimSpace(s[:end])
}
