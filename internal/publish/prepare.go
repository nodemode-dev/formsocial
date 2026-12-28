package publish

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type issue struct {
	status  int
	code    string
	message string
}

type prep struct {
	Post       contract.Post
	Variant    contract.Variant
	Conn       contract.Connector
	Info       contract.ConnectorInfo
	Account    *contract.Account
	AccountWhy string
	Choice     choice
	Count      int
	Limit      int
	Issues     []issue
}

func (p *prep) refuse(status int, code, message string) {
	p.Issues = append(p.Issues, issue{status: status, code: code, message: message})
}

func (p *prep) first() error {
	if len(p.Issues) == 0 {
		return nil
	}
	i := p.Issues[0]
	return httpx.Fail(i.status, i.code, i.message)
}

func (s *Service) loadVariant(ctx context.Context, variantID string) (contract.Post, contract.Variant, error) {
	posts, _, err := s.services()
	if err != nil {
		return contract.Post{}, contract.Variant{}, err
	}
	postID, err := s.postOfVariant(ctx, variantID)
	if err != nil {
		return contract.Post{}, contract.Variant{}, err
	}
	post, err := posts.Get(ctx, postID)
	if err != nil {
		return contract.Post{}, contract.Variant{}, err
	}
	for _, v := range post.Variants {
		if v.ID == variantID {
			return post, v, nil
		}
	}
	return contract.Post{}, contract.Variant{}, httpx.Fail(http.StatusNotFound, "not_found", "There is no such platform text. It may have been deleted; reload the post.")
}

func handleOf(a contract.Account) string {
	switch {
	case a.Handle != "":
		return a.Handle
	case a.Label != "":
		return a.Label
	}
	return a.ID
}

func publishable(status string) bool {
	return status == "approved" || status == "scheduled" || status == "published"
}

func (s *Service) prepare(ctx context.Context, post contract.Post, v contract.Variant, opt contract.PublishOptions) (*prep, error) {
	posts, accounts, err := s.services()
	if err != nil {
		return nil, err
	}
	p := &prep{Post: post, Variant: v}
	name := s.platformName(v.Platform)
	c, ok := s.Connector(v.Platform)
	if !ok {
		p.refuse(http.StatusConflict, "no_connector", fmt.Sprintf("FormSocial cannot post to %s yet, so this text has to be posted by hand.", name))
	} else {
		p.Conn = c
		p.Info = c.Info()
		if p.Info.Name != "" {
			name = p.Info.Name
		}
	}
	if !opt.DryRun && !publishable(post.Status) {
		p.refuse(http.StatusConflict, "not_approved", fmt.Sprintf("The post is marked %s. Only an approved or scheduled post can be published. Get it approved first.", strings.ReplaceAll(post.Status, "_", " ")))
	}
	if !opt.DryRun && v.Status == "published" {
		p.refuse(http.StatusConflict, "already_published", fmt.Sprintf("This %s text is already published. Make a new platform text if you want to post it again.", name))
	}
	p.Count, p.Limit = posts.Measure(v.Platform, v.Body, v.Link)
	if p.Limit > 0 && p.Count > p.Limit {
		p.refuse(http.StatusConflict, "too_long", fmt.Sprintf("The %s text is %d long and %s allows %d. Shorten it, then publish again.", name, p.Count, name, p.Limit))
	}
	if strings.TrimSpace(v.Body) == "" && strings.TrimSpace(v.Link) == "" {
		p.refuse(http.StatusConflict, "empty_text", fmt.Sprintf("The %s text is empty. Write it, then publish.", name))
	}
	if p.Conn == nil {
		p.AccountWhy = "No account is used, because FormSocial cannot post here."
	} else if err := s.chooseAccount(ctx, accounts, p, name, opt.AccountID); err != nil {
		return nil, err
	}
	if p.Conn != nil {
		if err := s.chooseAsset(ctx, p, name, opt.AssetID); err != nil {
			return nil, err
		}
		if p.Info.NeedsPublic && p.Choice.Asset != nil && (s.d.Services.Links == nil || !s.d.Services.Links.Available()) {
			p.refuse(http.StatusConflict, "no_public_url", fmt.Sprintf("%s fetches the file from a public web address, and FormSocial has none. Set FORMSOCIAL_PUBLIC_URL to the https address of this server and restart, then publish again.", name))
		}
	}
	return p, nil
}

func (s *Service) chooseAccount(ctx context.Context, accounts contract.Accounts, p *prep, name, accountID string) error {
	if accountID != "" {
		a, err := accounts.Get(ctx, accountID)
		var f *httpx.Failure
		if errors.As(err, &f) && f.Status == http.StatusNotFound {
			p.AccountWhy = "That account does not exist any more."
			p.refuse(http.StatusNotFound, "no_account", "That account does not exist any more. Reload and choose another.")
			return nil
		}
		if err != nil {
			return err
		}
		if a.Platform != p.Variant.Platform {
			p.AccountWhy = fmt.Sprintf("The chosen account is a %s account, not %s.", s.platformName(a.Platform), name)
			p.refuse(http.StatusConflict, "wrong_account", p.AccountWhy+" Choose one of the "+name+" accounts.")
			return nil
		}
		p.Account = &a
		p.AccountWhy = "Chosen by hand."
		if a.State == "expired" || a.State == "failed" {
			p.refuse(http.StatusConflict, "account_"+a.State, fmt.Sprintf("The %s account %s is %s. Connect it again under Accounts, then publish.", name, handleOf(a), a.State))
		}
		return nil
	}
	list, err := accounts.ForPlatform(ctx, p.Variant.Platform)
	if err != nil {
		return err
	}
	var usable []contract.Account
	for _, a := range list {
		if a.State == "ok" || a.State == "unchecked" {
			usable = append(usable, a)
		}
	}
	switch {
	case len(usable) == 1 && len(list) > 1:
		var out []string
		for _, a := range list {
			if a.ID != usable[0].ID {
				out = append(out, handleOf(a)+" is "+a.State)
			}
		}
		p.AccountWhy = fmt.Sprintf("Only %s can post on %s now: %s.", handleOf(usable[0]), name, strings.Join(out, ", "))
		p.refuse(http.StatusConflict, "choose_account", p.AccountWhy+" Choose the account to use.")
	case len(usable) == 1:
		a := usable[0]
		p.Account = &a
		p.AccountWhy = fmt.Sprintf("The only %s account that can post.", name)
	case len(usable) > 1:
		names := make([]string, 0, len(usable))
		for _, a := range usable {
			names = append(names, handleOf(a))
		}
		p.AccountWhy = fmt.Sprintf("There are %d %s accounts that could post: %s.", len(usable), name, strings.Join(names, ", "))
		p.refuse(http.StatusConflict, "choose_account", p.AccountWhy+" Choose one.")
	case len(list) > 0:
		names := make([]string, 0, len(list))
		for _, a := range list {
			names = append(names, handleOf(a)+" is "+a.State)
		}
		p.AccountWhy = fmt.Sprintf("No %s account can post now: %s.", name, strings.Join(names, ", "))
		p.refuse(http.StatusConflict, "no_account", p.AccountWhy+" Connect it again under Accounts, then publish.")
	default:
		p.AccountWhy = fmt.Sprintf("There is no %s account yet.", name)
		p.refuse(http.StatusConflict, "no_account", p.AccountWhy+" Add one under Accounts, then publish.")
	}
	return nil
}

func (s *Service) chooseAsset(ctx context.Context, p *prep, name, assetID string) error {
	if assetID == "" && p.Variant.AssetID != "" {
		assetID = p.Variant.AssetID
	}
	info := p.Info
	if len(info.Media) == 0 && p.Account != nil && strings.EqualFold(strings.TrimSpace(p.Account.Meta["clip_link"]), "on") {
		info.Media = []string{"video"}
	}
	if assetID == "" {
		ch, err := s.pick(ctx, p.Post, info)
		if err != nil {
			return err
		}
		p.Choice = ch
		if ch.Asset == nil && ch.Problem != "" && p.Info.NeedsMedia {
			p.refuse(http.StatusConflict, "no_media", ch.Problem)
		}
		return nil
	}
	media := s.d.Services.Media
	if media == nil {
		return httpx.Fail(http.StatusServiceUnavailable, "not_ready", "the media library is not running")
	}
	a, err := media.Get(ctx, assetID)
	var f *httpx.Failure
	if errors.As(err, &f) && f.Status == http.StatusNotFound {
		p.refuse(http.StatusNotFound, "no_media", "The chosen file is no longer in the library. Choose another.")
		return nil
	}
	if err != nil {
		return err
	}
	p.Choice = choice{Asset: &a, Render: a.Source == "render"}
	if !takes(info, a.Kind) {
		p.refuse(http.StatusConflict, "wrong_media", fmt.Sprintf("%s does not take a %s file here. Choose another file.", name, a.Kind))
		return nil
	}
	if len(p.Info.Aspects) > 0 && a.Kind == "video" && !contains(p.Info.Aspects, a.Aspect) {
		p.refuse(http.StatusConflict, "wrong_size", fmt.Sprintf("The clip %s is %s and %s takes %s. Choose a clip in one of those sizes.", a.Name, a.Aspect, name, strings.Join(p.Info.Aspects, ", ")))
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
