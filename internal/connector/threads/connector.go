package threads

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
	platform    = "threads"
	apiVersion  = "v1.0"
	envBase     = "FORMSOCIAL_THREADS_API_BASE"
	envPoll     = "FORMSOCIAL_THREADS_POLL_SECONDS"
	defaultBase = "https://graph.threads.net"
	linkTTL     = 1800
	quotaFloor  = 250
	resumeKey   = "resume_container"
	pollRounds  = 5
)

var _ contract.Connector = (*connector)(nil)

type connector struct{}

func New() contract.Connector { return &connector{} }

func (c *connector) Info() contract.ConnectorInfo {
	return contract.ConnectorInfo{
		Platform:    platform,
		Name:        "Threads",
		Mode:        "api",
		Aspects:     []string{"4x5", "9x16"},
		Media:       []string{"image", "video"},
		NeedsMedia:  false,
		NeedsPublic: true,
		OAuth:       false,
		Fields: []contract.CredentialField{
			{Name: "access_token", Label: "Access token", Help: "A long-lived Threads token with threads_basic and threads_content_publish. It lasts 60 days and FormSocial renews it when 10 days or fewer are left.", Secret: true, Filled: "owner"},
			{Name: "user_id", Label: "Threads user ID", Help: "The numeric ID of the Threads account. Leave it empty and Check fills it in.", Secret: false, Filled: "owner"},
			{Name: "expires_at", Label: "Token runs out", Help: "Kept by FormSocial. Unix time in milliseconds.", Secret: false, Filled: "connector"},
		},
		Setup:      setupText,
		Unverified: unverified,
	}
}

func (c *connector) Check(ctx context.Context, account contract.Account, credential map[string]string, client *http.Client) (string, map[string]string, error) {
	if strings.TrimSpace(credential["access_token"]) == "" {
		return "", nil, errors.New("Threads has no access token yet. Paste the long-lived token in the account settings.")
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
	if uid != "" && me.ID != "" && uid != me.ID {
		return "", nil, fmt.Errorf("The Threads token belongs to user %s, not %s. Paste a token for the right account, or clear the user ID.", me.ID, uid)
	}
	if uid == "" && me.ID != "" {
		updated = withChange(credential, updated, "user_id", me.ID)
	}
	return me.Username, updated, nil
}

func (c *connector) Publish(ctx context.Context, req contract.PublishRequest) (contract.PublishResult, error) {
	cred := req.Credential
	if strings.TrimSpace(cred["access_token"]) == "" {
		return failed("Threads has no access token yet. Paste the long-lived token in the account settings, then publish again.")
	}
	api := newAPI(req.HTTP, cred["access_token"])
	if id := strings.TrimSpace(req.Account.Meta[resumeKey]); id != "" && !req.DryRun {
		return c.resume(ctx, api, req, id)
	}
	post := buildPost(req)
	problems := validate(req.Asset, post)
	if req.DryRun {
		return c.dryRun(ctx, req, problems)
	}
	if len(problems) > 0 {
		return failed(strings.Join(problems, " "))
	}
	if req.Asset != nil {
		link, err := publicLink(ctx, req)
		if err != nil {
			return failed(err.Error())
		}
		post.mediaURL = link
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
	id, err := api.createContainer(ctx, uid, post)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	return c.finish(ctx, api, uid, id, updated, false)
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
	return c.finish(ctx, api, uid, id, updated, req.Account.Meta["resume_hold"] != "")
}

func (c *connector) finish(ctx context.Context, api *graphAPI, uid, id string, updated map[string]string, hold bool) (contract.PublishResult, error) {
	done, err := api.waitContainer(ctx, id, pollEvery())
	if errors.Is(err, errAlreadyOut) {
		return contract.PublishResult{State: contract.PublicationPublished, Note: "Threads says this post was already published, but gave no address for it. Look for it on the account.", Credential: updated}, nil
	}
	if err != nil {
		res, _ := failedWith(err.Error(), updated)
		return res, err
	}
	if !done {
		return contract.PublishResult{
			State:      contract.PublicationPending,
			RemoteID:   id,
			Note:       "Threads is still preparing the post. A later check will finish it; there is nothing to do now.",
			Credential: updated,
		}, nil
	}
	if hold {
		return contract.PublishResult{State: contract.PublicationFailed, Note: "The text changed or the post went back to review after this was sent to Threads, so FormSocial did not publish the prepared copy. Publish it again once it is approved.", Credential: updated}, nil
	}
	mediaID, err := api.publish(ctx, uid, id)
	if err != nil {
		return failedWith(err.Error(), updated)
	}
	res := contract.PublishResult{State: contract.PublicationPublished, RemoteID: mediaID, Credential: updated}
	if link, err := api.permalink(ctx, mediaID); err == nil && link != "" {
		res.RemoteURL = link
	} else {
		res.Note = "Threads published the post but did not give its address."
	}
	return res, nil
}

func (c *connector) dryRun(ctx context.Context, req contract.PublishRequest, problems []string) (contract.PublishResult, error) {
	if req.Asset != nil {
		if req.PublicLink == nil {
			problems = append(problems, noPublic)
		} else if link, err := req.PublicLink(ctx, 60); err != nil || !strings.HasPrefix(link, "https://") {
			problems = append(problems, noPublic)
		}
	}
	handle, updated, err := c.Check(ctx, req.Account, req.Credential, req.HTTP)
	if err != nil {
		problems = append(problems, err.Error())
	}
	if len(problems) > 0 {
		res := contract.PublishResult{State: contract.PublicationFailed, Note: "Dry run, nothing was posted. " + strings.Join(problems, " "), Credential: updated}
		return res, errors.New(res.Note)
	}
	note := fmt.Sprintf("Dry run, nothing was posted. Threads accepted the token for @%s and the post fits Threads' rules.", handle)
	return contract.PublishResult{State: contract.PublicationPublished, Note: note, Credential: updated}, nil
}

const noPublic = "Threads fetches the image or video from FormSocial, so FormSocial must be reachable at a public https address. Set FORMSOCIAL_PUBLIC_URL to that address and publish again."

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
	if me.ID == "" {
		return "", errors.New("Threads did not say which account the token belongs to. Fill in the Threads user ID and publish again.")
	}
	*updated = withChange(cred, *updated, "user_id", me.ID)
	return me.ID, nil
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
		return fmt.Errorf("Threads allows %d posts a day and %d have been used in the last 24 hours. Publish again tomorrow.", total, used)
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
