package instagram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	platform    = "instagram"
	apiVersion  = "v27.0"
	envBase     = "FORMSOCIAL_INSTAGRAM_API_BASE"
	envPoll     = "FORMSOCIAL_INSTAGRAM_POLL_SECONDS"
	defaultBase = "https://graph.instagram.com"
	linkTTL     = 1800
	quotaFloor  = 50
	resumeKey   = "resume_container"
)

var _ contract.Connector = (*connector)(nil)

type connector struct{}

func New() contract.Connector { return &connector{} }

func (c *connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:    platform,
		Name:        "Instagram",
		Mode:        "api",
		Aspects:     []string{"9x16", "4x5"},
		Media:       []string{"video", "image"},
		NeedsMedia:  true,
		NeedsPublic: true,
		OAuth:       false,
		Fields: []contract.CredentialField{
			{Name: "access_token", Label: "Access token", Help: "The long-lived token from Meta's developer tools (Generate token). It lasts 60 days and FormSocial renews it when 10 days or fewer are left.", Secret: true, Filled: "owner"},
			{Name: "user_id", Label: "Instagram account ID", Help: "The numeric ID of the professional account. Leave it empty and Check fills it in.", Secret: false, Filled: "owner"},
			{Name: "expires_at", Label: "Token runs out", Help: "Kept by FormSocial. Unix time in milliseconds.", Secret: false, Filled: "connector"},
		},
		Setup:      setupText,
		Unverified: unverified,
	}
}

func (c *connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	if strings.TrimSpace(credential["access_token"]) == "" {
		return "", nil, errors.New("Instagram has no access token yet. Paste the long-lived token from Meta's developer tools in the account settings.")
	}
	api := newAPI(client, credential["access_token"])
	updated, err := refreshIfDue(ctx, api, credential, time.Now())
	if err != nil {
		return "", nil, err
	}
	api.token = tokenOf(credential, updated)
	me, err := api.me(ctx)
	if err != nil {
		return "", nil, err
	}
	uid := strings.TrimSpace(credential["user_id"])
	if uid != "" && me.UserID != "" && uid != me.UserID {
		return "", nil, fmt.Errorf("The Instagram token belongs to account %s, not %s. Paste a token for the right account, or clear the account ID.", me.UserID, uid)
	}
	if uid == "" && me.UserID != "" {
		updated = withChange(credential, updated, "user_id", me.UserID)
	}
	return me.Username, updated, nil
}

func (c *connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	cred := req.Credential
	if strings.TrimSpace(cred["access_token"]) == "" {
		return failed("Instagram has no access token yet. Paste the long-lived token from Meta's developer tools in the account settings, then publish again.")
	}
	api := newAPI(req.HTTP, cred["access_token"])
	if id := strings.TrimSpace(req.Account.Meta[resumeKey]); id != "" && !req.DryRun {
		return c.resume(ctx, api, req, id)
	}
	caption, notes := buildCaption(req)
	problems := validate(req.Asset, caption)
	if req.DryRun {
		return c.dryRun(ctx, req, problems, notes)
	}
	if len(problems) > 0 {
		return failed(strings.Join(problems, " "))
	}
	link, err := publicLink(ctx, req)
	if err != nil {
		return failed(err.Error())
	}
	updated, err := refreshQuietly(ctx, api, cred)
	if err != nil {
		return failed(err.Error())
	}
	uid, err := userID(ctx, api, cred, &updated)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	if err := checkQuota(ctx, api, uid); err != nil {
		return failedWith(err.Error(), updated)
	}
	id, err := api.createContainer(ctx, uid, req.Asset, link, caption)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	return c.finish(ctx, api, uid, id, notes, updated, false)
}

func (c *connector) resume(ctx context.Context, api *graphAPI, req contract.PublishRequest, id string) (contract.PublishResult, error) {
	updated, err := refreshQuietly(ctx, api, req.Credential)
	if err != nil {
		return failed(err.Error())
	}
	uid, err := userID(ctx, api, req.Credential, &updated)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	return c.finish(ctx, api, uid, id, nil, updated, req.Account.Meta["resume_hold"] != "")
}

func (c *connector) finish(ctx context.Context, api *graphAPI, uid, id string, notes []string, updated map[string]string, hold bool) (contract.PublishResult, error) {
	done, err := api.waitContainer(ctx, id, pollEvery())
	if errors.Is(err, errAlreadyOut) {
		notes = append(notes, "Instagram says this post was already published, but gave no address for it. Look for it on the account.")
		return contract.PublishResult{State: contract.PublicationPublished, Note: strings.Join(notes, " "), Credential: updated}, nil
	}
	if err != nil {
		res, _ := failedWith(err.Error(), updated)
		return res, err
	}
	if !done {
		return contract.PublishResult{
			State:      contract.PublicationPending,
			RemoteID:   id,
			Note:       "Instagram is still preparing the post. A later check will finish it; there is nothing to do now.",
			Credential: updated,
		}, nil
	}
	if hold {
		return contract.PublishResult{State: contract.PublicationFailed, Note: "The text changed or the post went back to review after this was sent to Instagram, so FormSocial did not publish the prepared copy. Publish it again once it is approved.", Credential: updated}, nil
	}
	mediaID, err := api.publish(ctx, uid, id)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	res := contract.PublishResult{State: contract.PublicationPublished, RemoteID: mediaID, Credential: updated}
	if link, err := api.permalink(ctx, mediaID); err == nil && link != "" {
		res.RemoteURL = link
	} else {
		notes = append(notes, "Instagram published the post but did not give its address.")
	}
	res.Note = strings.Join(notes, " ")
	return res, nil
}

func (c *connector) dryRun(ctx context.Context, req contract.PublishRequest, problems, notes []string) (contract.PublishResult, error) {
	if req.PublicLink == nil {
		problems = append(problems, noPublic)
	} else if link, err := req.PublicLink(ctx, 60); err != nil || !strings.HasPrefix(link, "https://") {
		problems = append(problems, noPublic)
	}
	handle, updated, err := c.Check(ctx, req.Account, req.Credential, req.HTTP)
	if err != nil {
		problems = append(problems, err.Error())
	}
	if len(problems) > 0 {
		res := contract.PublishResult{State: contract.PublicationFailed, Note: "Dry run, nothing was posted. " + strings.Join(problems, " "), Credential: updated}
		return res, errors.New(res.Note)
	}
	note := fmt.Sprintf("Dry run, nothing was posted. Instagram accepted the token for @%s and the post fits Instagram's rules.", handle)
	if len(notes) > 0 {
		note += " " + strings.Join(notes, " ")
	}
	return contract.PublishResult{State: contract.PublicationPublished, Note: note, Credential: updated}, nil
}

const noPublic = "Instagram fetches the image or video from FormSocial, so FormSocial must be reachable at a public https address. Set FORMSOCIAL_PUBLIC_URL to that address and publish again."

func publicLink(ctx context.Context, req contract.PublishRequest) (string, error) {
	if req.PublicLink == nil {
		return "", errors.New(noPublic)
	}
	link, err := req.PublicLink(ctx, linkTTL)
	if err != nil || !strings.HasPrefix(link, "https://") {
		return "", errors.New(noPublic)
	}
	return link, nil
}

func userID(ctx context.Context, api *graphAPI, cred map[string]string, updated *map[string]string) (string, error) {
	if uid := strings.TrimSpace(cred["user_id"]); uid != "" {
		return uid, nil
	}
	me, err := api.me(ctx)
	if err != nil {
		return "", err
	}
	if me.UserID == "" {
		return "", errors.New("Instagram did not say which account the token belongs to. Fill in the Instagram account ID and publish again.")
	}
	*updated = withChange(cred, *updated, "user_id", me.UserID)
	return me.UserID, nil
}

func checkQuota(ctx context.Context, api *graphAPI, uid string) error {
	used, total, err := api.quota(ctx, uid)
	if err != nil {
		return err
	}
	if total <= 0 || total > quotaFloor {
		total = quotaFloor
	}
	if used >= total {
		return fmt.Errorf("Instagram allows %d posts a day from FormSocial and %d have been used in the last 24 hours. Publish again tomorrow.", total, used)
	}
	return nil
}

func pollEvery() time.Duration {
	if n, err := strconv.Atoi(os.Getenv(envPoll)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return time.Minute
}

func failed(msg string) (contract.PublishResult, error) {
	return failedWith(msg, nil)
}

func failedWith(msg string, updated map[string]string) (contract.PublishResult, error) {
	return contract.PublishResult{State: contract.PublicationFailed, Note: msg, Credential: updated}, errors.New(msg)
}
