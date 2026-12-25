package threads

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
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    int    `json:"code"`
	Subcode int    `json:"error_subcode"`
	UserMsg string `json:"error_user_msg"`
}

func (e *metaError) Error() string {
	msg := e.UserMsg
	if msg == "" {
		msg = e.Message
	}
	if strings.Contains(msg, "THREADS_API__LINK_LIMIT_EXCEEDED") {
		return "Threads refused the post: it has more than 5 links. Remove some and publish again."
	}
	if msg == "" {
		msg = "no reason was given"
	}
	return "Threads refused the request: " + strings.TrimRight(msg, ".") + ". Check the post and the account, then publish again."
}

func (g *graphAPI) do(ctx context.Context, method, path string, versioned bool, params url.Values, out any) error {
	u := g.base
	if versioned {
		u += "/" + apiVersion
	}
	u += path
	p := url.Values{}
	for k, v := range params {
		p[k] = v
	}
	p.Set("access_token", g.token)
	var body io.Reader
	if method == http.MethodGet {
		u += "?" + p.Encode()
	} else {
		body = strings.NewReader(p.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return errors.New("FormSocial could not build the request to Threads. Check FORMSOCIAL_THREADS_API_BASE.")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req, sent := contract.Watch(req)
	resp, err := g.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		failed := fmt.Errorf("FormSocial could not reach Threads (%v). Check the internet connection and try again.", err)
		if ctx.Err() != nil {
			failed = errors.New("FormSocial stopped waiting for Threads.")
		}
		if sent() {
			return contract.Unanswered(failed)
		}
		return failed
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return contract.Unanswered(errors.New("Threads' answer was cut off. Try again."))
	}
	var wrap struct {
		Error *metaError `json:"error"`
	}
	var refused error
	if json.Unmarshal(raw, &wrap) == nil && wrap.Error != nil {
		refused = wrap.Error
	} else if resp.StatusCode >= 300 {
		refused = fmt.Errorf("Threads answered with status %d. Try again later.", resp.StatusCode)
	}
	if refused != nil {
		if resp.StatusCode >= 500 {
			return contract.Unanswered(refused)
		}
		return refused
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return contract.Unanswered(errors.New("Threads gave an answer FormSocial could not read. Try again later."))
	}
	return nil
}

type meInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func (g *graphAPI) me(ctx context.Context) (meInfo, error) {
	var out meInfo
	err := g.do(ctx, http.MethodGet, "/me", true, url.Values{"fields": {"id,username"}}, &out)
	return out, err
}

func (g *graphAPI) quota(ctx context.Context, uid string) (int, int, error) {
	type entry struct {
		Usage  int `json:"quota_usage"`
		Config struct {
			Total int `json:"quota_total"`
		} `json:"config"`
	}
	var out struct {
		entry
		Data []entry `json:"data"`
	}
	if err := g.do(ctx, http.MethodGet, "/"+url.PathEscape(uid)+"/threads_publishing_limit", true, url.Values{"fields": {"quota_usage,config"}}, &out); err != nil {
		return 0, 0, err
	}
	if len(out.Data) > 0 {
		return out.Data[0].Usage, out.Data[0].Config.Total, nil
	}
	return out.Usage, out.Config.Total, nil
}

func (g *graphAPI) createContainer(ctx context.Context, uid string, p threadPost) (string, error) {
	v := url.Values{"media_type": {p.mediaType}}
	if p.text != "" {
		v.Set("text", p.text)
	}
	switch p.mediaType {
	case "IMAGE":
		v.Set("image_url", p.mediaURL)
	case "VIDEO":
		v.Set("video_url", p.mediaURL)
	default:
		if p.linkAttachment != "" {
			v.Set("link_attachment", p.linkAttachment)
		}
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := g.do(ctx, http.MethodPost, "/"+url.PathEscape(uid)+"/threads", true, v, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("Threads did not return a container for the post. Publish again.")
	}
	return out.ID, nil
}

var errAlreadyOut = errors.New("already published")

type finalError string

func (e finalError) Error() string { return string(e) }

func (finalError) Final() bool { return true }

func (g *graphAPI) waitContainer(ctx context.Context, id string, every time.Duration) (bool, error) {
	for i := 0; ; i++ {
		var out struct {
			Status       string `json:"status"`
			ErrorMessage string `json:"error_message"`
		}
		if err := g.do(ctx, http.MethodGet, "/"+url.PathEscape(id), true, url.Values{"fields": {"status,error_message"}}, &out); err != nil {
			return false, err
		}
		switch out.Status {
		case "FINISHED":
			return true, nil
		case "ERROR":
			return false, finalError("Threads could not prepare the post: " + reason(out.ErrorMessage))
		case "EXPIRED":
			return false, finalError("Threads threw the prepared post away because it was not published within 24 hours. Publish the post again to start over.")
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
	err := g.do(ctx, http.MethodPost, "/"+url.PathEscape(uid)+"/threads_publish", true, url.Values{"creation_id": {creation}}, &out)
	if contract.IsUnanswered(err) || err == nil && out.ID == "" {
		return "", contract.LostPost("Threads", "did not confirm the post after it was sent")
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
	if err := g.do(ctx, http.MethodGet, "/refresh_access_token", false, url.Values{"grant_type": {"th_refresh_token"}}, &out); err != nil {
		return out, err
	}
	if out.AccessToken == "" || out.ExpiresIn <= 0 {
		return out, errors.New("Threads did not return a renewed token. Make a new long-lived token and paste it in the account settings.")
	}
	return out, nil
}
