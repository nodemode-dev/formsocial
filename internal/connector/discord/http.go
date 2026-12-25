package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const maxWait = 120 * time.Second

func send(ctx context.Context, client *http.Client, build func() (*http.Request, error)) (*http.Response, []byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	for attempt := 0; ; attempt++ {
		req, err := build()
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			var op *net.OpError
			if req.Method == http.MethodPost && !(errors.As(err, &op) && op.Op == "dial") {
				return nil, nil, errors.New("The connection to Discord dropped before it answered. " + contract.MayHavePosted)
			}
			return nil, nil, errors.New("FormSocial could not reach Discord. Check the internet connection and try again.")
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests || attempt > 0 {
			return resp, raw, nil
		}
		wait := retryAfter(resp, raw)
		if wait > maxWait {
			return resp, raw, nil
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, nil, ctx.Err()
		case <-t.C:
		}
	}
}

func retryAfter(resp *http.Response, raw []byte) time.Duration {
	var e discordError
	if json.Unmarshal(raw, &e) == nil && e.RetryAfter > 0 {
		return time.Duration(math.Ceil(e.RetryAfter*1000)) * time.Millisecond
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(resp.Header.Get("Retry-After")), 64); err == nil && v > 0 {
		return time.Duration(math.Ceil(v*1000)) * time.Millisecond
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset-After")), 64); err == nil && v > 0 {
		return time.Duration(math.Ceil(v*1000)) * time.Millisecond
	}
	return time.Second
}

func waitWords(d time.Duration) string {
	s := int(math.Ceil(d.Seconds()))
	if s < 120 {
		return fmt.Sprintf("%d seconds", s)
	}
	return fmt.Sprintf("%d minutes", (s+59)/60)
}
