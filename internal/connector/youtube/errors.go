package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type apiError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Errors  []struct {
			Domain  string `json:"domain"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"errors"`
	} `json:"error"`
}

func readAPIError(resp *http.Response) (int, string, string) {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyLen))
	var e apiError
	_ = json.Unmarshal(raw, &e)
	reason := ""
	if len(e.Error.Errors) > 0 {
		reason = e.Error.Errors[0].Reason
	}
	return resp.StatusCode, reason, strings.TrimSpace(e.Error.Message)
}

func quotaSentence() string {
	return "YouTube refused the upload: this Google Cloud project has used its upload quota for today. " +
		"The quota resets daily, and the default allows " + strconv.Itoa(dailyUploads) + " uploads a day for the whole project. " +
		"Publish again tomorrow, or ask Google for more quota in Google Cloud."
}

func mapAPIError(action string, status int, reason, message string) error {
	switch reason {
	case "quotaExceeded", "dailyLimitExceeded":
		return errors.New(quotaSentence())
	case "uploadLimitExceeded":
		return errors.New("YouTube refused the upload: the channel has reached its own daily upload limit. YouTube sets this limit for the channel, apart from the project quota. Publish again tomorrow.")
	case "rateLimitExceeded", "userRateLimitExceeded":
		return errors.New("YouTube asked FormSocial to slow down. Wait a few minutes and publish again.")
	case "youtubeSignupRequired":
		return errors.New("This Google account has no YouTube channel, so it cannot upload. Create a channel on YouTube with this account, then connect the account again.")
	case "authError", "authorizationRequired":
		return errors.New("YouTube did not accept the sign-in. Press Connect on the YouTube account and sign in with Google again.")
	case "forbidden", "channelForbidden":
		return errors.New("YouTube says this channel cannot upload through FormSocial. Check in YouTube Studio that the channel can upload videos and has no strikes or holds, then connect the account again.")
	case "forbiddenPrivacySetting":
		return errors.New("YouTube refused the privacy setting for this video. Set the account's privacy to public, unlisted or private and publish again.")
	case "invalidTitle":
		return errors.New("YouTube refused the video title. Keep it under 100 characters without < or > and publish again.")
	case "invalidDescription":
		return errors.New("YouTube refused the description. Shorten the YouTube text and publish again.")
	case "invalidCategoryId":
		return errors.New("YouTube does not know the category set on this account. Change or clear category_id on the YouTube account and publish again.")
	case "mediaBodyRequired":
		return errors.New("YouTube received no video. Publish again.")
	}
	if status == http.StatusUnauthorized {
		return errors.New("YouTube did not accept the sign-in. Press Connect on the YouTube account and sign in with Google again.")
	}
	if status == http.StatusForbidden {
		return errors.New("YouTube refused the request: the account or project is not allowed to do this. Check that the YouTube Data API is turned on in Google Cloud and that the channel can upload, then try again.")
	}
	if message == "" {
		message = http.StatusText(status)
	}
	return fmt.Errorf("YouTube refused to %s (status %d): %s. Fix that and try again.", action, status, strings.TrimSuffix(message, "."))
}

func plainNetErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}

func retryable(status int) bool {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}
