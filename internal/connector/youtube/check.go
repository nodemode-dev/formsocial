package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type channelList struct {
	Items []struct {
		ID      string `json:"id"`
		Snippet struct {
			Title     string `json:"title"`
			CustomURL string `json:"customUrl"`
		} `json:"snippet"`
	} `json:"items"`
}

func (connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	t := newTokens(credential, client)
	handle, err := t.channel(ctx)
	return handle, t.updated(), err
}

func (t *tokens) channel(ctx context.Context) (string, error) {
	q := url.Values{}
	q.Set("part", "snippet")
	q.Set("mine", "true")
	resp, err := t.do(ctx, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase()+pathChannels+"?"+q.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		return req, nil
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		status, reason, message := readAPIError(resp)
		return "", mapAPIError("read the channel", status, reason, message)
	}
	var list channelList
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return "", errors.New("YouTube sent a channel answer FormSocial could not read. Try again in a minute.")
	}
	if len(list.Items) == 0 {
		return "", errors.New("This Google account has no YouTube channel, so it cannot upload. Create a channel on YouTube with this account, then connect the account again.")
	}
	ch := list.Items[0]
	if h := strings.TrimSpace(ch.Snippet.CustomURL); h != "" {
		return h, nil
	}
	if h := strings.TrimSpace(ch.Snippet.Title); h != "" {
		return h, nil
	}
	return ch.ID, nil
}

func (t *tokens) do(ctx context.Context, build func(token string) (*http.Request, error)) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		token, err := t.access(ctx)
		if err != nil {
			return nil, err
		}
		req, err := build(token)
		if err != nil {
			return nil, err
		}
		resp, err := t.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("FormSocial could not reach YouTube. Check the internet connection and try again. (%s)", plainNetErr(err))
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			resp.Body.Close()
			if err := t.refresh(ctx); err != nil {
				return nil, err
			}
			continue
		}
		return resp, nil
	}
}
