package reddit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	titleLimit   = 300
	clipLinkTTL  = 30 * 24 * 3600
	flairIDLimit = 36
)

type connector struct{}

func New() contract.Connector { return connector{} }

func (connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:   "reddit",
		Name:       "Reddit",
		Mode:       "api",
		Aspects:    []string{"16x9", "4x5"},
		Media:      []string{},
		NeedsMedia: false,
		Fields: []contract.CredentialField{
			{Name: "client_id", Label: "App id", Help: "The short code under the app name on https://www.reddit.com/prefs/apps.", Secret: false},
			{Name: "client_secret", Label: "App secret", Help: "The value labelled secret on the same page. Keep it private.", Secret: true},
			{Name: "username", Label: "Reddit username", Help: "The account that posts, without u/. It must be listed as a developer of the app.", Secret: false},
			{Name: "password", Label: "Reddit password", Help: "The password of that account. Reddit's script apps sign in with it.", Secret: true},
			{Name: "access_token", Label: "Access token", Help: "Filled in by FormSocial. It lasts one hour.", Secret: true, Filled: "connector"},
			{Name: "token_expires", Label: "Token expiry", Help: "Filled in by FormSocial.", Secret: false, Filled: "connector"},
		},
		Setup: "Signed in to Reddit as the account that will post, open https://www.reddit.com/prefs/apps and press \"are you a developer? create an app...\". Pick the type script (it can only act for your own account), give it a name such as FormSocial, and enter any redirect address (for example http://localhost:8080/unused); it is not used. Copy the app id (under the name) and the secret into this account with your username and password. Reddit's help center says use of its Data API needs a sign-up for non-commercial use and Reddit's permission for commercial use: register the app as its pages ask before posting. Account settings: subreddit (needed: where posts go) and flair_id (needed if the subreddit requires flair). Reddit's documented API has no way to upload a video or picture for a post, so posts are text or link only; a link to the clip is added to text posts only when the account's clip_link setting is on (off by default; the link stops working after 30 days).",
		Unverified: []string{
			"Whether a personal script app posting to your own subreddit needs Reddit's approval, and whether company posts count as commercial use, are not stated on the pages that could be read.",
			"The answer shape of /api/submit (json.errors and json.data.url, id, name) is not documented; FormSocial reads it carefully and falls back to plain words.",
			"Reddit's error codes (RATELIMIT, flair required, subreddit rules) are not documented; FormSocial matches them by name and always shows Reddit's own message.",
			"The text body limit of a text post is not documented, so FormSocial does not cut the body.",
			"Whether the password sign-in works on an account with two-factor login is not documented.",
			"Nothing was run against the real Reddit.",
		},
	}
}

type me struct {
	Name string `json:"name"`
}

func identity(ctx context.Context, s *session) (string, error) {
	resp, raw, err := s.call(ctx, http.MethodGet, "/api/v1/me?raw_json=1", nil)
	if err != nil {
		return "", err
	}
	if resp.StatusCode/100 != 2 {
		return "", statusError("read the account name", resp, raw)
	}
	var m me
	if err := json.Unmarshal(raw, &m); err != nil || m.Name == "" {
		return "", errors.New("Reddit answered the account check in an unexpected way. Try again later.")
	}
	return m.Name, nil
}

func (connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	s, err := newSession(credential, client)
	if err != nil {
		return "", nil, err
	}
	name, err := identity(ctx, s)
	if err != nil {
		return "", s.updated(), err
	}
	return "u/" + name, s.updated(), nil
}

func subreddit(meta map[string]string) string {
	sr := strings.TrimSpace(meta["subreddit"])
	sr = strings.TrimPrefix(sr, "/")
	return strings.TrimPrefix(sr, "r/")
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-3])) + "..."
}

func (connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	s, err := newSession(req.Credential, req.HTTP)
	if err != nil {
		return contract.PublishResult{}, err
	}
	sr := subreddit(req.Account.Meta)
	if sr == "" {
		return contract.PublishResult{Credential: s.updated()}, errors.New("This Reddit account has no subreddit to post to. Set Subreddit in the account's settings, then publish again.")
	}
	if req.DryRun {
		name, err := identity(ctx, s)
		if err != nil {
			return contract.PublishResult{Credential: s.updated()}, err
		}
		return contract.PublishResult{State: contract.PublicationPublished, Note: "Dry run: signed in to Reddit as u/" + name + " and posted nothing to r/" + sr + ".", Credential: s.updated()}, nil
	}
	title := strings.TrimSpace(req.Variant.Label)
	if title == "" {
		title = strings.TrimSpace(req.Post.Title)
	}
	if title == "" {
		return contract.PublishResult{}, errors.New("Reddit needs a title. Give the variant a label or the post a title, then publish again.")
	}
	var notes []string
	if utf8.RuneCountInString(title) > titleLimit {
		title = cut(title, titleLimit)
		notes = append(notes, "The title was cut to Reddit's 300 characters.")
	}
	form := url.Values{"api_type": {"json"}, "raw_json": {"1"}, "sr": {sr}, "title": {title}, "sendreplies": {"true"}, "resubmit": {"true"}, "nsfw": {"false"}}
	if flair := strings.TrimSpace(req.Account.Meta["flair_id"]); flair != "" {
		if len(flair) > flairIDLimit {
			return contract.PublishResult{}, errors.New("The Reddit flair id is longer than 36 characters. Copy it again from the subreddit's flair settings and publish again.")
		}
		form.Set("flair_id", flair)
	}
	link := strings.TrimSpace(req.Variant.Link)
	text := strings.TrimSpace(req.Variant.Body)
	clip := ""
	wantClip := strings.EqualFold(strings.TrimSpace(req.Account.Meta["clip_link"]), "on")
	if req.Asset != nil && wantClip {
		clip = publicLink(ctx, req)
	}
	if link != "" {
		form.Set("kind", "link")
		form.Set("url", link)
		if text != "" {
			notes = append(notes, "Reddit link posts carry no body, so the text was not posted.")
		}
	} else {
		if clip != "" {
			if text != "" {
				text += "\n\n"
			}
			text += "[Watch the clip](" + clip + ")"
		}
		form.Set("kind", "self")
		form.Set("text", text)
	}
	if req.Asset != nil {
		switch {
		case clip != "" && link == "":
			notes = append(notes, "Reddit's documented API cannot upload a clip, so a link to it was added to the post instead. That link stops working after 30 days.")
		case clip != "":
			notes = append(notes, "Reddit's documented API cannot upload a clip, so it was not attached. A link post has no body, so there was no place for a link to the clip: "+clip)
		case wantClip:
			notes = append(notes, "Reddit's documented API cannot upload a clip, so it was not attached. A link to the clip could not be made: set the public address in Settings, Publishing.")
		default:
			notes = append(notes, "Reddit's documented API cannot upload a clip, so it was not attached. To add a link to the clip to text posts, edit this account and turn on Link to the clip in text posts.")
		}
	}
	resp, raw, err := s.call(ctx, http.MethodPost, "/api/submit", form)
	if contract.IsUnanswered(err) {
		return contract.PublishResult{Credential: s.updated()}, contract.LostPost("Reddit", "did not answer after the post was sent")
	}
	if err != nil {
		return contract.PublishResult{Credential: s.updated()}, err
	}
	var a submitAnswer
	jerr := json.Unmarshal(raw, &a)
	if ps := problems(a); len(ps) > 0 {
		return contract.PublishResult{Credential: s.updated()}, errors.New(sentence(ps[0], sr))
	}
	if resp.StatusCode >= 500 {
		return contract.PublishResult{Credential: s.updated()}, contract.LostPost("Reddit", "answered with status "+strconv.Itoa(resp.StatusCode)+" after the post was sent")
	}
	if resp.StatusCode/100 != 2 {
		return contract.PublishResult{Credential: s.updated()}, statusError("submit the post", resp, raw)
	}
	out := contract.PublishResult{State: contract.PublicationPublished, Credential: s.updated()}
	if jerr == nil {
		out.RemoteID = a.JSON.Data.Name
		if out.RemoteID == "" {
			out.RemoteID = a.JSON.Data.ID
		}
		out.RemoteURL = a.JSON.Data.URL
	}
	if out.RemoteURL == "" {
		notes = append(notes, "Reddit accepted the post but did not send back its address. Look for it on https://www.reddit.com/r/"+sr+"/new/.")
	}
	out.Note = strings.Join(notes, " ")
	return out, nil
}

func publicLink(ctx context.Context, req contract.PublishRequest) string {
	if req.PublicLink == nil {
		return ""
	}
	link, err := req.PublicLink(ctx, clipLinkTTL)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(link)
}
