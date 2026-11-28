package instagram

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	tokenLife   = 60 * 24 * time.Hour
	minAge      = 24 * time.Hour
	renewWithin = 10 * 24 * time.Hour
)

func refreshIfDue(ctx context.Context, api *graphAPI, cred map[string]string, now time.Time) (map[string]string, error) {
	exp, _ := strconv.ParseInt(strings.TrimSpace(cred["expires_at"]), 10, 64)
	if exp <= 0 {
		if ans, err := api.refresh(ctx); err == nil {
			return applyToken(cred, nil, ans, now), nil
		}
		return withChange(cred, nil, "expires_at", strconv.FormatInt(now.Add(tokenLife).UnixMilli(), 10)), nil
	}
	left := time.UnixMilli(exp).Sub(now)
	if left <= 0 {
		return nil, expiredError(fmt.Sprintf("The Instagram token ran out on %s. Generate a new long-lived token in Meta's developer tools and paste it in the account settings.", time.UnixMilli(exp).UTC().Format("2 January 2006")))
	}
	if left > renewWithin || left > tokenLife-minAge {
		return nil, nil
	}
	ans, err := api.refresh(ctx)
	if err != nil {
		var me *metaError
		if errors.As(err, &me) {
			return nil, fmt.Errorf("Instagram would not renew the token, which runs out on %s. Generate a new long-lived token in Meta's developer tools and paste it in the account settings.", time.UnixMilli(exp).UTC().Format("2 January 2006"))
		}
		return nil, err
	}
	return applyToken(cred, nil, ans, now), nil
}

type expiredError string

func (e expiredError) Error() string { return string(e) }

func refreshQuietly(ctx context.Context, api *graphAPI, cred map[string]string) (map[string]string, error) {
	updated, err := refreshIfDue(ctx, api, cred, time.Now())
	var gone expiredError
	if errors.As(err, &gone) {
		return nil, err
	}
	api.token = tokenOf(cred, updated)
	return updated, nil
}

func applyToken(cred, updated map[string]string, ans tokenAnswer, now time.Time) map[string]string {
	updated = withChange(cred, updated, "access_token", ans.AccessToken)
	exp := now.Add(time.Duration(ans.ExpiresIn) * time.Second).UnixMilli()
	return withChange(cred, updated, "expires_at", strconv.FormatInt(exp, 10))
}

func withChange(cred, updated map[string]string, key, value string) map[string]string {
	if updated == nil {
		updated = make(map[string]string, len(cred)+1)
		for k, v := range cred {
			updated[k] = v
		}
	}
	updated[key] = value
	return updated
}

func tokenOf(cred, updated map[string]string) string {
	if updated != nil && updated["access_token"] != "" {
		return updated["access_token"]
	}
	return cred["access_token"]
}
