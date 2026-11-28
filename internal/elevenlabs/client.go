package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	maxRetries   = 4
	maxBodyBytes = 256 << 20
	backoffBase  = time.Second
	busyWait     = 3 * time.Second
)

type reply struct {
	status    int
	body      []byte
	requestID string
	cost      int64
	hasCost   bool
}

func (s *Service) call(ctx context.Context, method, path string, query url.Values, in any) (reply, error) {
	key := s.key(ctx)
	if key == "" {
		return reply{}, httpx.Fail(http.StatusConflict, "elevenlabs_not_configured", "No ElevenLabs key is set. Add your key in Settings, then try again.")
	}
	var payload []byte
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return reply{}, err
		}
		payload = b
	}
	target := s.base() + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	for attempt := 0; ; attempt++ {
		rep, err := s.once(ctx, method, target, key, payload)
		if err != nil {
			return reply{}, err
		}
		if rep.status >= 200 && rep.status < 300 {
			return rep, nil
		}
		apiErr := parseError(rep)
		if rep.status != http.StatusTooManyRequests || attempt >= maxRetries {
			return reply{}, apiErr.failure(key)
		}
		wait := backoff(attempt)
		if apiErr.code == "concurrent_limit_exceeded" || apiErr.code == "too_many_concurrent_requests" {
			wait = busyWait + jitter(busyWait)
		}
		s.d.Log.Info("elevenlabs asked us to slow down", "code", apiErr.code, "attempt", attempt+1, "wait", wait.String())
		if err := sleep(ctx, wait); err != nil {
			return reply{}, err
		}
	}
}

func (s *Service) once(ctx context.Context, method, target, key string, payload []byte) (reply, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("xi-api-key", key)
	req.Header.Set("Accept", "*/*")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := s.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return reply{}, ctxErr
		}
		return reply{}, httpx.Fail(http.StatusBadGateway, "elevenlabs_unreachable", "ElevenLabs could not be reached. Check the internet connection and try again.")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return reply{}, ctxErr
		}
		return reply{}, httpx.Fail(http.StatusBadGateway, "elevenlabs_cut_off", "The answer from ElevenLabs was cut off. Try again.")
	}
	if len(data) > maxBodyBytes {
		return reply{}, httpx.Fail(http.StatusBadGateway, "elevenlabs_too_large", "ElevenLabs sent back more data than this app accepts.")
	}
	rep := reply{status: res.StatusCode, body: data, requestID: strings.TrimSpace(res.Header.Get("request-id"))}
	if c := strings.TrimSpace(res.Header.Get("character-cost")); c != "" {
		if n, err := strconv.ParseInt(c, 10, 64); err == nil {
			rep.cost, rep.hasCost = n, true
		}
	}
	return rep, nil
}

func backoff(attempt int) time.Duration {
	d := backoffBase << attempt
	return d + jitter(d)
}

func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(d)))
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type apiError struct {
	status    int
	kind      string
	code      string
	message   string
	requestID string
}

type detailObject struct {
	Type      string `json:"type"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Status    string `json:"status"`
	RequestID string `json:"request_id"`
	Param     string `json:"param"`
}

type detailItem struct {
	Loc  []any  `json:"loc"`
	Msg  string `json:"msg"`
	Type string `json:"type"`
}

func parseError(rep reply) apiError {
	e := apiError{status: rep.status, requestID: rep.requestID}
	var env struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(rep.body, &env) != nil || len(env.Detail) == 0 {
		return e
	}
	raw := bytes.TrimSpace(env.Detail)
	switch {
	case len(raw) > 0 && raw[0] == '{':
		var d detailObject
		if json.Unmarshal(raw, &d) == nil {
			e.kind = d.Type
			e.code = d.Code
			if e.code == "" {
				e.code = d.Status
			}
			e.message = d.Message
			if d.RequestID != "" {
				e.requestID = d.RequestID
			}
		}
	case len(raw) > 0 && raw[0] == '[':
		var items []detailItem
		if json.Unmarshal(raw, &items) == nil {
			parts := make([]string, 0, len(items))
			for _, it := range items {
				where := locText(it.Loc)
				if where != "" {
					parts = append(parts, where+": "+it.Msg)
				} else {
					parts = append(parts, it.Msg)
				}
			}
			e.kind = "validation_error"
			e.message = strings.Join(parts, "; ")
		}
	case len(raw) > 0 && raw[0] == '"':
		var msg string
		if json.Unmarshal(raw, &msg) == nil {
			e.message = msg
		}
	}
	return e
}

func locText(loc []any) string {
	parts := make([]string, 0, len(loc))
	for _, p := range loc {
		switch v := p.(type) {
		case string:
			if v != "body" {
				parts = append(parts, v)
			}
		case float64:
			parts = append(parts, strconv.Itoa(int(v)))
		}
	}
	return strings.Join(parts, ".")
}

var quotaCodes = map[string]bool{
	"insufficient_credits": true,
	"quota_exceeded":       true,
}

func (e apiError) said(key string) string {
	msg := strings.TrimSpace(e.message)
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "[key]")
	}
	if len(msg) > 500 {
		msg = msg[:500] + "..."
	}
	out := ""
	if msg != "" {
		out = " ElevenLabs said: " + strings.TrimRight(msg, ".") + "."
	}
	if e.requestID != "" {
		out += " Request id " + e.requestID + "."
	}
	return out
}

func (e apiError) failure(key string) error {
	tail := e.said(key)
	switch {
	case quotaCodes[e.code] || e.kind == "payment_required" || e.status == http.StatusPaymentRequired:
		return httpx.Fail(http.StatusPaymentRequired, "elevenlabs_no_credits", "Your ElevenLabs credits ran out. Add credits or wait for the monthly reset, then try again."+tail)
	case e.status == http.StatusUnauthorized:
		return httpx.Fail(http.StatusBadGateway, "elevenlabs_key_refused", "The ElevenLabs key was refused. Check the key in Settings."+tail)
	case e.status == http.StatusForbidden:
		return httpx.Fail(http.StatusForbidden, "elevenlabs_forbidden", "ElevenLabs does not allow this for your key or plan."+tail)
	case e.status == http.StatusNotFound:
		return httpx.Fail(http.StatusNotFound, "elevenlabs_not_found", "ElevenLabs could not find what was asked for."+tail)
	case e.status == http.StatusTooManyRequests:
		return httpx.Fail(http.StatusTooManyRequests, "elevenlabs_busy", "ElevenLabs is busy and asked us to slow down. Wait a minute and try again."+tail)
	case e.status == http.StatusBadRequest || e.status == http.StatusUnprocessableEntity:
		return httpx.Fail(http.StatusBadRequest, "elevenlabs_refused", "ElevenLabs refused the request."+tail)
	case e.status == http.StatusServiceUnavailable:
		return httpx.Fail(http.StatusBadGateway, "elevenlabs_unavailable", "ElevenLabs is not available right now. Try again later."+tail)
	default:
		return httpx.Fail(http.StatusBadGateway, "elevenlabs_failed", fmt.Sprintf("ElevenLabs answered with an error (status %d).", e.status)+tail)
	}
}

func decode(rep reply, into any) error {
	if err := json.Unmarshal(rep.body, into); err != nil {
		return errors.Join(httpx.Fail(http.StatusBadGateway, "elevenlabs_bad_answer", "ElevenLabs sent an answer this app could not read."), err)
	}
	return nil
}
