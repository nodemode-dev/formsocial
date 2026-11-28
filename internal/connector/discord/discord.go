package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type connector struct{}

func New() contract.Connector { return connector{} }

func (connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:   "discord",
		Name:       "Discord",
		Mode:       "api",
		Aspects:    []string{"4x5", "9x16", "16x9"},
		Media:      []string{"image", "video"},
		NeedsMedia: false,
		Fields: []contract.CredentialField{
			{Name: "webhook_url", Label: "Webhook address", Help: "In Discord, open the channel settings, then Integrations, Webhooks, New Webhook, and Copy Webhook URL. It starts with https://discord.com/api/webhooks/. Anyone with it can post in the channel, so keep it private.", Secret: true},
		},
		Setup: "In your Discord server, open the settings of the channel where posts should appear (you need the Manage Webhooks permission). Choose Integrations, then Webhooks, then New Webhook. Give it a name such as FormAI and a picture if you like, check the channel, and press Copy Webhook URL. Paste that address here. Posts appear under the webhook's name and cannot ping @everyone, @here, roles or people. Files up to 20 MiB are attached; bigger files are left out, or replaced by a link when public links are turned on. Forum channels are not supported yet: pick a text or announcement channel.",
		Unverified: []string{
			"Whether a webhook may send files above 20 MiB in a boosted server is not stated; FormSocial always uses 20 MiB.",
			"Whether an uploaded MP4 plays inline in the channel is not stated in Discord's developer documents.",
			"The message link form https://discord.com/channels/<server>/<channel>/<message> is shown only by example in Discord's change log.",
			"The webhook token alphabet is not stated; FormSocial accepts letters, digits, - and _.",
			"Nothing was run against the real Discord.",
		},
	}
}

type hookInfo struct {
	ID        string `json:"id"`
	Type      int    `json:"type"`
	GuildID   string `json:"guild_id"`
	ChannelID string `json:"channel_id"`
	Name      string `json:"name"`
}

func (connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	w, err := parseWebhook(credential)
	if err != nil {
		return "", nil, err
	}
	info, err := readHook(ctx, client, w)
	if err != nil {
		return "", nil, err
	}
	return handleOf(info), map[string]string{"guild_id": info.GuildID, "channel_id": info.ChannelID}, nil
}

func handleOf(info hookInfo) string {
	name := info.Name
	if name == "" {
		name = "Webhook"
	}
	return name + " in channel " + info.ChannelID
}

func readHook(ctx context.Context, client *http.Client, w webhook) (hookInfo, error) {
	var info hookInfo
	resp, raw, err := send(ctx, client, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, w.endpoint(), nil)
	})
	if err != nil {
		return info, err
	}
	if resp.StatusCode/100 != 2 {
		return info, statusError("check the webhook", resp, raw)
	}
	if err := json.Unmarshal(raw, &info); err != nil || info.ID == "" {
		return info, errors.New("Discord answered the webhook check in an unexpected way. Try again later.")
	}
	return info, nil
}

type discordError struct {
	Message    string  `json:"message"`
	Code       int     `json:"code"`
	RetryAfter float64 `json:"retry_after"`
	Global     bool    `json:"global"`
}

func statusError(what string, resp *http.Response, raw []byte) error {
	var e discordError
	_ = json.Unmarshal(raw, &e)
	switch resp.StatusCode {
	case http.StatusNotFound:
		return errors.New("Discord says this webhook no longer exists. Make a new webhook in the channel settings, paste its address in the account, and try again.")
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.New("Discord refused the webhook address. Copy it again from the channel settings, paste it in the account, and try again.")
	case http.StatusRequestEntityTooLarge:
		return errors.New("Discord refused the post because the file is too large. Use a smaller file (20 MiB at most) and publish again.")
	case http.StatusTooManyRequests:
		return fmt.Errorf("Discord says too many posts were sent. Wait %s and try again.", waitWords(retryAfter(resp, raw)))
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("Discord had a problem on its side (status %d) when trying to %s. Try again in a few minutes.", resp.StatusCode, what)
	}
	if e.Message != "" {
		return fmt.Errorf("Discord refused the request to %s: %s. Fix that and try again.", what, e.Message)
	}
	return fmt.Errorf("Discord refused the request to %s (status %d). Try again later.", what, resp.StatusCode)
}
