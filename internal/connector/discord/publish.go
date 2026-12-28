package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	contentLimit = 2000
	fileLimit    = 20 << 20
	linkTTL      = 30 * 24 * 3600
)

type message struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
}

type payload struct {
	Content         string           `json:"content"`
	AllowedMentions map[string]any   `json:"allowed_mentions"`
	Attachments     []map[string]any `json:"attachments,omitempty"`
}

func compose(body, link string) string {
	text := strings.TrimSpace(body)
	link = strings.TrimSpace(link)
	if link != "" && !strings.Contains(text, link) {
		if text != "" {
			text += "\n"
		}
		text += link
	}
	return text
}

func (connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	w, err := parseWebhook(req.Credential)
	if err != nil {
		return contract.PublishResult{}, err
	}
	text := compose(req.Variant.Body, req.Variant.Link)
	if n := utf8.RuneCountInString(text); n > contentLimit {
		return contract.PublishResult{}, fmt.Errorf("Discord allows %d characters in a message and this one has %d. Shorten it and publish again.", contentLimit, n)
	}
	info, err := readHook(ctx, req.HTTP, w)
	if err != nil {
		return contract.PublishResult{}, err
	}
	if req.DryRun {
		return contract.PublishResult{State: contract.PublicationPublished, Note: "Dry run: the Discord webhook " + handleOf(info) + " answered, and nothing was posted."}, nil
	}
	var notes []string
	file := ""
	if req.Asset != nil && req.AssetPath != "" {
		st, err := os.Stat(req.AssetPath)
		if err != nil {
			return contract.PublishResult{}, errors.New("FormSocial could not read the file to attach. Check that the media file still exists and publish again.")
		}
		if st.Size() <= fileLimit {
			file = req.AssetPath
		} else {
			over := fmt.Sprintf("%.1f MB", float64(st.Size()-fileLimit)/1e6)
			if link := publicLink(ctx, req); link != "" && utf8.RuneCountInString(text)+1+utf8.RuneCountInString(link) <= contentLimit {
				text = compose(text, link)
				notes = append(notes, "The file is "+over+" over Discord's 20 MiB limit, so a link to it was posted instead. The link stops working after 30 days.")
			} else {
				notes = append(notes, "The file was not attached: it is "+over+" over Discord's 20 MiB limit. The text was posted alone.")
			}
		}
	}
	if text == "" && file == "" {
		return contract.PublishResult{}, errors.New("Discord has nothing to post. Write the text or attach a file, then publish again.")
	}
	build := func() (*http.Request, error) { return jsonRequest(ctx, w, text) }
	if file != "" {
		build = func() (*http.Request, error) { return fileRequest(ctx, w, text, file, req.Asset) }
	}
	resp, raw, err := send(ctx, req.HTTP, build)
	if err != nil {
		return contract.PublishResult{}, err
	}
	if resp.StatusCode >= 500 {
		return contract.PublishResult{}, contract.LostPost("Discord", fmt.Sprintf("answered with status %d after the post was sent", resp.StatusCode))
	}
	if resp.StatusCode/100 != 2 {
		return contract.PublishResult{}, statusError("post the message", resp, raw)
	}
	var m message
	if err := json.Unmarshal(raw, &m); err != nil || m.ID == "" {
		return contract.PublishResult{State: contract.PublicationPublished, Note: strings.TrimSpace("Discord accepted the post but did not send back its id, so there is no link to it. " + strings.Join(notes, " "))}, nil
	}
	channel := m.ChannelID
	if channel == "" {
		channel = info.ChannelID
	}
	out := contract.PublishResult{State: contract.PublicationPublished, RemoteID: m.ID, Note: strings.Join(notes, " ")}
	if info.GuildID != "" && channel != "" {
		out.RemoteURL = "https://discord.com/channels/" + info.GuildID + "/" + channel + "/" + m.ID
	}
	return out, nil
}

func publicLink(ctx context.Context, req contract.PublishRequest) string {
	if req.PublicLink == nil {
		return ""
	}
	link, err := req.PublicLink(ctx, linkTTL)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(link)
}

func body(text string, files []map[string]any) ([]byte, error) {
	return json.Marshal(payload{Content: text, AllowedMentions: map[string]any{"parse": []string{}}, Attachments: files})
}

func postURL(w webhook) string { return w.endpoint() + "?wait=true" }

func jsonRequest(ctx context.Context, w webhook, text string) (*http.Request, error) {
	b, err := body(text, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL(w), bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	return r, nil
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "", "\n", "")

func fileRequest(ctx context.Context, w webhook, text, path string, asset *contract.Asset) (*http.Request, error) {
	name := filepath.Base(path)
	kind := mime.TypeByExtension(filepath.Ext(path))
	if asset != nil && asset.Mime != "" {
		kind = asset.Mime
	}
	if kind == "" {
		kind = "application/octet-stream"
	}
	meta, err := body(text, []map[string]any{{"id": 0, "filename": name}})
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("FormSocial could not read the file to attach. Check that the media file still exists and publish again.")
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer f.Close()
		err := func() error {
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", `form-data; name="payload_json"`)
			h.Set("Content-Type", "application/json")
			part, err := mw.CreatePart(h)
			if err != nil {
				return err
			}
			if _, err := part.Write(meta); err != nil {
				return err
			}
			h = textproto.MIMEHeader{}
			h.Set("Content-Disposition", `form-data; name="files[0]"; filename="`+quoteEscaper.Replace(name)+`"`)
			h.Set("Content-Type", kind)
			part, err = mw.CreatePart(h)
			if err != nil {
				return err
			}
			if _, err := io.Copy(part, f); err != nil {
				return err
			}
			return mw.Close()
		}()
		pw.CloseWithError(err)
	}()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL(w), pr)
	if err != nil {
		pr.Close()
		return nil, err
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r, nil
}
