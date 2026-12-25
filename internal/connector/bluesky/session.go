package bluesky

import (
	"bytes"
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

const (
	defaultService = "https://bsky.social"
	defaultVideo   = "https://video.bsky.app"
	rateLimited    = "Bluesky is limiting how fast this account can act. Wait a few minutes and try again."
)

type session struct {
	base   string
	client *http.Client
	cred   map[string]string
}

type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("%d %s %s", e.Status, e.Code, e.Message) }

func serviceBase(account map[string]string) string {
	if v := strings.TrimSpace(os.Getenv("FORMSOCIAL_BLUESKY_BASE")); v != "" {
		return strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(account["service"]); v != "" {
		return strings.TrimRight(v, "/")
	}
	return defaultService
}

func videoBase() string {
	if v := strings.TrimSpace(os.Getenv("FORMSOCIAL_BLUESKY_VIDEO_BASE")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return defaultVideo
}

func newSession(account map[string]string, cred map[string]string, client *http.Client) *session {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	c := map[string]string{}
	for k, v := range cred {
		c[k] = v
	}
	return &session{base: serviceBase(account), client: client, cred: c}
}

type sessionReply struct {
	AccessJwt  string          `json:"accessJwt"`
	RefreshJwt string          `json:"refreshJwt"`
	Handle     string          `json:"handle"`
	DID        string          `json:"did"`
	DIDDoc     json.RawMessage `json:"didDoc"`
}

func (s *session) take(r sessionReply) {
	s.cred["access_jwt"] = r.AccessJwt
	s.cred["refresh_jwt"] = r.RefreshJwt
	s.cred["did"] = r.DID
	s.cred["handle"] = r.Handle
	var doc struct {
		Service []struct {
			ID       string `json:"id"`
			Endpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	}
	if len(r.DIDDoc) > 0 && json.Unmarshal(r.DIDDoc, &doc) == nil {
		for _, sv := range doc.Service {
			if strings.HasSuffix(sv.ID, "#atproto_pds") {
				if u, err := url.Parse(sv.Endpoint); err == nil && u.Host != "" {
					s.cred["pds_host"] = u.Host
				}
			}
		}
	}
}

func (s *session) login(ctx context.Context) error {
	id, pw := strings.TrimSpace(s.cred["identifier"]), s.cred["app_password"]
	if id == "" || pw == "" {
		return errors.New("Bluesky needs the handle or email and an app password. Fill in both and try again.")
	}
	body, _ := json.Marshal(map[string]string{"identifier": id, "password": pw})
	var r sessionReply
	err := s.do(ctx, "POST", s.base+"/xrpc/com.atproto.server.createSession", "application/json", "", func() io.Reader { return bytes.NewReader(body) }, &r)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && (ae.Status == 401 || ae.Status == 400) {
			return errors.New("Bluesky did not accept the sign-in. Check the handle or email and use an app password made in Bluesky settings.")
		}
		return err
	}
	s.take(r)
	return nil
}

func (s *session) refresh(ctx context.Context) error {
	rt := s.cred["refresh_jwt"]
	if rt == "" {
		return s.login(ctx)
	}
	var r sessionReply
	err := s.do(ctx, "POST", s.base+"/xrpc/com.atproto.server.refreshSession", "", rt, nil, &r)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status != 429 && ae.Status < 500 {
			return s.login(ctx)
		}
		return err
	}
	s.take(r)
	return nil
}

func (s *session) ensure(ctx context.Context) error {
	if s.cred["access_jwt"] != "" && s.cred["did"] != "" {
		return nil
	}
	return s.refresh(ctx)
}

func (s *session) authed(ctx context.Context, method, rawURL, ctype string, body func() io.Reader, out any) error {
	err := s.do(ctx, method, rawURL, ctype, s.cred["access_jwt"], body, out)
	var ae *apiError
	if errors.As(err, &ae) && (ae.Status == 401 || ae.Code == "ExpiredToken") {
		if rerr := s.refresh(ctx); rerr != nil {
			return rerr
		}
		return s.do(ctx, method, rawURL, ctype, s.cred["access_jwt"], body, out)
	}
	return err
}

func (s *session) create(ctx context.Context, rawURL string, body func() io.Reader, out any) error {
	post := func() error {
		return s.do(ctx, "POST", rawURL, "application/json", s.cred["access_jwt"], body, out)
	}
	err := post()
	var ae *apiError
	if errors.As(err, &ae) && (ae.Status == 401 || ae.Code == "ExpiredToken") {
		if rerr := s.refresh(ctx); rerr != nil {
			return rerr
		}
		err = post()
	}
	if contract.IsUnanswered(err) {
		return contract.LostPost("Bluesky", "did not give a readable answer after the post was sent")
	}
	if errors.As(err, &ae) && ae.Status >= 500 {
		return contract.LostPost("Bluesky", "answered with status "+itoa(ae.Status)+" after the post was sent")
	}
	return err
}

func (s *session) do(ctx context.Context, method, rawURL, ctype, bearer string, body func() io.Reader, out any) error {
	var rd io.Reader
	if body != nil {
		rd = body()
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("Accept", "application/json")
	req, sent := contract.Watch(req)
	resp, err := s.client.Do(req)
	if err != nil {
		failed := errors.New("Bluesky could not be reached. Check the connection and try again.")
		if sent() {
			return contract.Unanswered(failed)
		}
		return failed
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 429 {
		return &apiError{Status: 429, Code: "RateLimitExceeded", Message: rateLimited}
	}
	if resp.StatusCode >= 300 {
		var e struct{ Error, Message string }
		_ = json.Unmarshal(raw, &e)
		return &apiError{Status: resp.StatusCode, Code: e.Error, Message: e.Message}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return contract.Unanswered(errors.New("Bluesky sent an answer that FormSocial could not read. Try again."))
		}
	}
	return nil
}

func plain(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.Status == 429:
		return errors.New(rateLimited)
	case ae.Status >= 500:
		return errors.New("Bluesky had a problem on its side. Try again in a few minutes.")
	}
	msg := strings.TrimSpace(ae.Message)
	if msg == "" {
		msg = ae.Code
	}
	return fmt.Errorf("Bluesky refused the request: %s. Fix that and publish again.", msg)
}
