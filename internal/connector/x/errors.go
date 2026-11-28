package x

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type problem struct {
	Type    string `json:"type"`
	Title   string `json:"title"`
	Detail  string `json:"detail"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type errorAnswer struct {
	problem
	Errors []problem `json:"errors"`
}

func reasonOf(raw []byte) (string, string) {
	var e errorAnswer
	_ = json.Unmarshal(raw, &e)
	parts := []problem{e.problem}
	parts = append(parts, e.Errors...)
	var words, kinds []string
	for _, p := range parts {
		for _, s := range []string{p.Detail, p.Message, p.Title} {
			if s = strings.TrimSpace(s); s != "" {
				words = append(words, s)
				break
			}
		}
		kinds = append(kinds, p.Type, p.Title, p.Detail, p.Message)
	}
	return strings.Join(words, "; "), strings.ToLower(strings.Join(kinds, " "))
}

func (c *Connector) apiError(what string, resp *http.Response, raw []byte) error {
	reason, all := reasonOf(raw)
	status := resp.StatusCode
	switch {
	case status == http.StatusTooManyRequests || strings.Contains(all, "rate limit"):
		when := "the limit resets"
		if sec, err := strconv.ParseInt(resp.Header.Get("x-rate-limit-reset"), 10, 64); err == nil && sec > 0 {
			when = time.Unix(sec, 0).UTC().Format("15:04 UTC on 2 January 2006")
		}
		return fmt.Errorf("X says too many requests were sent (%s). Wait until %s and publish again.", what, when)
	case strings.Contains(all, "duplicate"):
		return errors.New("X refused the post because it is the same as a post already on the account. Change the text and publish again.")
	case strings.Contains(all, "too long") || strings.Contains(all, "length") && strings.Contains(all, "text"):
		return fmt.Errorf("X refused the post: the text is too long. Shorten it to %d characters (a link counts as 23) and publish again.", textLimit)
	case status == http.StatusPaymentRequired || strings.Contains(all, "credit") || strings.Contains(all, "spend"):
		return errors.New("X refused the request because the app has no API credits left or reached its spending limit. Add credits or raise the limit in the X Developer Console, then publish again. Compose mode posts for free.")
	case status == http.StatusForbidden && (strings.Contains(all, "client-not-enrolled") || strings.Contains(all, "tier") || strings.Contains(all, "access level") || strings.Contains(all, "not permitted") || strings.Contains(all, "oauth1-permissions")):
		return fmt.Errorf("X says this app may not do this (%s). Check in the X Developer Console that the app has Read and write permission and that API access is set up, then connect again. X said: %s", what, orStatus(reason, status))
	case status == http.StatusForbidden:
		return fmt.Errorf("X refused the request (%s). X said: %s. Fix that and publish again.", what, orStatus(reason, status))
	case status >= 500:
		return fmt.Errorf("X had a problem on its side (%s, status %d). Wait a few minutes and publish again.", what, status)
	}
	return fmt.Errorf("X refused the request (%s). X said: %s.", what, orStatus(reason, status))
}

func orStatus(reason string, status int) string {
	if reason != "" {
		return reason
	}
	return "status " + strconv.Itoa(status)
}
