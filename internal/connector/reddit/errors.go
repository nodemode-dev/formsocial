package reddit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type submitAnswer struct {
	JSON struct {
		Errors [][]any `json:"errors"`
		Data   struct {
			URL  string `json:"url"`
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	} `json:"json"`
}

type apiProblem struct {
	code    string
	message string
	field   string
}

func problems(a submitAnswer) []apiProblem {
	var out []apiProblem
	for _, e := range a.JSON.Errors {
		var p apiProblem
		for i, v := range e {
			s, _ := v.(string)
			switch i {
			case 0:
				p.code = strings.ToUpper(s)
			case 1:
				p.message = s
			case 2:
				p.field = s
			}
		}
		out = append(out, p)
	}
	return out
}

func waitFrom(resp *http.Response) string {
	v, err := strconv.ParseFloat(strings.TrimSpace(resp.Header.Get("X-Ratelimit-Reset")), 64)
	if err != nil || v <= 0 {
		return "a few minutes"
	}
	s := int(v + 0.999)
	if s < 120 {
		return fmt.Sprintf("%d seconds", s)
	}
	return fmt.Sprintf("%d minutes", (s+59)/60)
}

func sentence(p apiProblem, sr string) string {
	msg := strings.TrimSpace(p.message)
	if msg == "" {
		msg = strings.ToLower(strings.ReplaceAll(p.code, "_", " "))
	}
	all := p.code + " " + strings.ToUpper(msg)
	switch {
	case strings.Contains(all, "RATELIMIT") || strings.Contains(all, "DOING THAT TOO MUCH"):
		return "Reddit says you are posting too often (" + msg + "). Wait that long and publish again."
	case strings.Contains(all, "FLAIR"):
		return "r/" + sr + " requires a flair on posts (" + msg + "). Put a flair id in the account's flair_id setting and publish again."
	case strings.Contains(all, "SUBREDDIT_NOEXIST") || strings.Contains(all, "SUBREDDIT_NOTALLOWED") || strings.Contains(all, "SUBREDDIT_REQUIRED"):
		return "Reddit refused the post for r/" + sr + " (" + msg + "). Check the subreddit name in the account settings and that this account may post there, then publish again."
	case strings.Contains(all, "NO_SELFS") || strings.Contains(all, "NO_LINKS") || strings.Contains(all, "SUBMIT_VALIDATION") || strings.Contains(all, "RULE"):
		return "r/" + sr + " refused the post because of its rules (" + msg + "). Change the post or the subreddit settings and publish again."
	case strings.Contains(all, "TOO_LONG"):
		return "Reddit refused the post: a field is too long (" + msg + "). Shorten it and publish again."
	case strings.Contains(all, "ALREADY_SUB"):
		return "Reddit says this link was already posted in r/" + sr + ". Change the link or post it as text, then publish again."
	}
	return "Reddit refused the post (" + msg + "). Fix that and publish again."
}

func statusError(what string, resp *http.Response, raw []byte) error {
	var e struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
		Reason  string `json:"reason"`
	}
	_ = json.Unmarshal(raw, &e)
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.Header.Get("X-Ratelimit-Remaining") == "0":
		return fmt.Errorf("Reddit says too many requests were sent. Wait %s and try again.", waitFrom(resp))
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("Reddit refused the sign-in token when trying to %s. Check the account fields and try again.", what)
	case resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("Reddit says this account may not %s. Check that the account may post in the subreddit and that the app has Data API access, then try again.", what)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("Reddit could not find what was needed to %s. Check the subreddit name and try again.", what)
	case resp.StatusCode >= 500:
		return fmt.Errorf("Reddit had a problem on its side (status %d) when trying to %s. Try again in a few minutes.", resp.StatusCode, what)
	}
	if e.Reason != "" {
		return fmt.Errorf("Reddit refused the request to %s (%s). Try again later.", what, e.Reason)
	}
	if e.Message != "" {
		return fmt.Errorf("Reddit refused the request to %s (%s). Try again later.", what, e.Message)
	}
	return fmt.Errorf("Reddit refused the request to %s (status %d). Try again later.", what, resp.StatusCode)
}
