package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type graphAPI struct {
	http  *http.Client
	base  string
	token string
}

func newAPI(client *http.Client, token string) *graphAPI {
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(envBase)), "/")
	if base == "" {
		base = defaultBase
	}
	return &graphAPI{http: client, base: base, token: token}
}

type metaError struct {
	Message   string `json:"message"`
	Type      string `json:"type"`
	Code      int    `json:"code"`
	Subcode   int    `json:"error_subcode"`
	UserTitle string `json:"error_user_title"`
	UserMsg   string `json:"error_user_msg"`
}

func (e *metaError) Error() string {
	if why, ok := subcodes[e.Subcode]; ok {
		return "Instagram refused the request: " + why
	}
	msg := e.UserMsg
	if msg == "" {
		msg = e.Message
	}
	if msg == "" {
		msg = "no reason was given"
	}
	return "Instagram refused the request: " + strings.TrimRight(msg, ".") + ". Check the post and the account, then publish again."
}

func (g *graphAPI) do(ctx context.Context, method, path string, versioned bool, params url.Values, out any) error {
	u := g.base
	if versioned {
		u += "/" + apiVersion
	}
	u += path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return errors.New("FormSocial could not build the request to Instagram. Check FORMSOCIAL_INSTAGRAM_API_BASE.")
	}
	if versioned {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	req, sent := contract.Watch(req)
	resp, err := g.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		failed := fmt.Errorf("FormSocial could not reach Instagram (%v). Check the internet connection and try again.", err)
		if ctx.Err() != nil {
			failed = errors.New("FormSocial stopped waiting for Instagram.")
		}
		if sent() {
			return contract.Unanswered(failed)
		}
		return failed
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return contract.Unanswered(errors.New("Instagram's answer was cut off. Try again."))
	}
	var wrap struct {
		Error *metaError `json:"error"`
	}
	var refused error
	if json.Unmarshal(body, &wrap) == nil && wrap.Error != nil {
		refused = wrap.Error
	} else if resp.StatusCode >= 300 {
		refused = fmt.Errorf("Instagram answered with status %d. Try again later.", resp.StatusCode)
	}
	if refused != nil {
		if resp.StatusCode >= 500 {
			return contract.Unanswered(refused)
		}
		return refused
	}
	if out != nil && json.Unmarshal(body, out) != nil {
		return contract.Unanswered(errors.New("Instagram gave an answer FormSocial could not read. Try again later."))
	}
	return nil
}

type meInfo struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
}

func (g *graphAPI) me(ctx context.Context) (meInfo, error) {
	var out struct {
		meInfo
		Data []meInfo `json:"data"`
	}
	if err := g.do(ctx, http.MethodGet, "/me", true, url.Values{"fields": {"user_id,username"}}, &out); err != nil {
		return meInfo{}, err
	}
	if out.Username == "" && len(out.Data) > 0 {
		return out.Data[0], nil
	}
	return out.meInfo, nil
}

func (g *graphAPI) quota(ctx context.Context, uid string) (int, int, error) {
	type entry struct {
		Usage  int `json:"quota_usage"`
		Config struct {
			Total int `json:"quota_total"`
		} `json:"config"`
	}
	var out struct {
		Data []entry `json:"data"`
	}
	if err := g.do(ctx, http.MethodGet, "/"+url.PathEscape(uid)+"/content_publishing_limit", true, url.Values{"fields": {"quota_usage,config"}}, &out); err != nil {
		return 0, 0, err
	}
	if len(out.Data) == 0 {
		return 0, 0, nil
	}
	return out.Data[0].Usage, out.Data[0].Config.Total, nil
}

func (g *graphAPI) createContainer(ctx context.Context, uid string, asset *contract.Asset, link, caption string) (string, error) {
	p := url.Values{"caption": {caption}}
	if asset.Kind == "video" {
		p.Set("media_type", "REELS")
		p.Set("video_url", link)
		p.Set("share_to_feed", "true")
	} else {
		p.Set("image_url", link)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := g.do(ctx, http.MethodPost, "/"+url.PathEscape(uid)+"/media", true, p, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("Instagram did not return a container for the post. Publish again.")
	}
	return out.ID, nil
}

func (g *graphAPI) status(ctx context.Context, id string) (string, string, error) {
	var out struct {
		StatusCode string `json:"status_code"`
		Status     string `json:"status"`
	}
	err := g.do(ctx, http.MethodGet, "/"+url.PathEscape(id), true, url.Values{"fields": {"status_code,status"}}, &out)
	return out.StatusCode, out.Status, err
}

var errAlreadyOut = errors.New("already published")

type finalError string

func (e finalError) Error() string { return string(e) }

func (finalError) Final() bool { return true }

func (g *graphAPI) waitContainer(ctx context.Context, id string, every time.Duration) (bool, error) {
	for i := 0; ; i++ {
		code, status, err := g.status(ctx, id)
		if err != nil {
			return false, err
		}
		switch code {
		case "FINISHED":
			return true, nil
		case "ERROR":
			return false, finalError("Instagram could not prepare the post: " + reason(status))
		case "EXPIRED":
			return false, finalError("Instagram threw the prepared post away because it was not published within 24 hours. Publish the post again to start over.")
		case "PUBLISHED":
			return false, errAlreadyOut
		}
		if i >= pollRounds {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-time.After(every):
		}
	}
}

func (g *graphAPI) publish(ctx context.Context, uid, creation string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := g.do(ctx, http.MethodPost, "/"+url.PathEscape(uid)+"/media_publish", true, url.Values{"creation_id": {creation}}, &out)
	if contract.IsUnanswered(err) || err == nil && out.ID == "" {
		return "", contract.LostPost("Instagram", "did not confirm the post after it was sent")
	}
	if err != nil {
		return "", err
	}
	return out.ID, nil
}

func (g *graphAPI) permalink(ctx context.Context, mediaID string) (string, error) {
	var out struct {
		Permalink string `json:"permalink"`
	}
	err := g.do(ctx, http.MethodGet, "/"+url.PathEscape(mediaID), true, url.Values{"fields": {"permalink"}}, &out)
	return out.Permalink, err
}

type tokenAnswer struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

func (g *graphAPI) refresh(ctx context.Context) (tokenAnswer, error) {
	var out tokenAnswer
	p := url.Values{"grant_type": {"ig_refresh_token"}, "access_token": {g.token}}
	if err := g.do(ctx, http.MethodGet, "/refresh_access_token", false, p, &out); err != nil {
		return out, err
	}
	if out.AccessToken == "" || out.ExpiresIn <= 0 {
		return out, errors.New("Instagram did not return a renewed token. Generate a new one in Meta's developer tools and paste it in the account settings.")
	}
	return out, nil
}
