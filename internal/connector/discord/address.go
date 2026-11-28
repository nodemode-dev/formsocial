package discord

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

const (
	defaultBase = "https://discord.com/api"
	baseEnv     = "FORMSOCIAL_DISCORD_API_BASE"
	userAgent   = "DiscordBot (https://github.com/nodemode-dev/formsocial, 0.3.0)"
)

var webhookForm = regexp.MustCompile(`^https://discord\.com(/api(?:/v[0-9]+)?)/webhooks/([0-9]{1,20})/([A-Za-z0-9_-]{1,200})/?$`)

var errAddress = errors.New("The Discord webhook address does not look right. Copy it again from the channel settings in Discord (Integrations, Webhooks, Copy Webhook URL). It starts with https://discord.com/api/webhooks/.")

type webhook struct {
	base  string
	id    string
	token string
}

func parseWebhook(credential map[string]string) (webhook, error) {
	raw := strings.TrimSpace(credential["webhook_url"])
	m := webhookForm.FindStringSubmatch(raw)
	if m == nil {
		return webhook{}, errAddress
	}
	base := "https://discord.com" + m[1]
	if env := strings.TrimRight(strings.TrimSpace(os.Getenv(baseEnv)), "/"); env != "" {
		base = env
	}
	return webhook{base: base, id: m[2], token: m[3]}, nil
}

func (w webhook) endpoint() string {
	return w.base + "/webhooks/" + w.id + "/" + w.token
}
