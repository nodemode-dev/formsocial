package publish

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	recentDefault = 50
	recentMax     = 200
	resumeKey     = "resume_container"
	holdKey       = "resume_hold"
)

func (s *Service) Recent(ctx context.Context, limit int) ([]contract.Publication, error) {
	if limit <= 0 {
		limit = recentDefault
	}
	if limit > recentMax {
		limit = recentMax
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+pubColumns+` FROM publications ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Publication{}
	for rows.Next() {
		p, err := scanPub(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *Service) settle(ctx context.Context, pub contract.Publication) (contract.Publication, error) {
	bg := context.WithoutCancel(ctx)
	saved, err := s.finishPub(bg, pub)
	if err != nil {
		return saved, err
	}
	s.tell(saved)
	if hk := s.d.Services.Hooks; hk != nil && !saved.DryRun {
		switch saved.State {
		case contract.PublicationFailed:
			hk.Emit(bg, contract.EventPublicationFailed, saved)
		case contract.PublicationPublished:
			hk.Emit(bg, contract.EventPublicationDone, saved)
		}
	}
	return saved, nil
}

func (s *Service) Posted(ctx context.Context, id, address string) (contract.Publication, error) {
	pub, err := s.Publication(ctx, id)
	if err != nil {
		return pub, err
	}
	name := s.platformName(pub.Platform)
	if pub.State != contract.PublicationHandoff || pub.DryRun {
		return pub, httpx.Fail(http.StatusConflict, "not_handoff", fmt.Sprintf("This %s entry is not waiting to be posted by hand, so there is nothing to confirm. Reload the Publish screen.", name))
	}
	address = strings.TrimSpace(address)
	u, perr := url.Parse(address)
	if perr != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return pub, httpx.Fail(http.StatusBadRequest, "bad_address", fmt.Sprintf("That is not a web address. Open the post on %s, copy its address from the browser and paste it here.", name))
	}
	pub.State, pub.RemoteURL = contract.PublicationPublished, address
	pub.Note = "Posted by hand."
	if err := s.markVariant(context.WithoutCancel(ctx), pub.VariantID, contract.PublishResult{RemoteID: pub.RemoteID, RemoteURL: address}); err != nil {
		return pub, err
	}
	saved, err := s.settle(ctx, pub)
	if err != nil {
		return saved, err
	}
	s.closeOpenHandoffs(context.WithoutCancel(ctx), saved)
	return saved, nil
}

func (s *Service) closeOpenHandoffs(ctx context.Context, done contract.Publication) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id FROM publications WHERE variant_id = ? AND state = ? AND dry_run = 0 AND id <> ?`, done.VariantID, contract.PublicationHandoff, done.ID)
	if err != nil {
		s.d.Log.Warn("could not look for older hand-offs", "variant", done.VariantID, "err", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		other, err := s.Publication(ctx, id)
		if err != nil {
			continue
		}
		other.State, other.RemoteURL, other.Note = contract.PublicationPublished, done.RemoteURL, "Posted by hand. Confirmed on a later entry for the same text."
		if closed, err := s.finishPub(ctx, other); err == nil {
			s.tell(closed)
		}
	}
}

func (s *Service) Resume(ctx context.Context, id string) (contract.Publication, error) {
	pub, err := s.Publication(ctx, id)
	if err != nil {
		return pub, err
	}
	name := s.platformName(pub.Platform)
	if pub.State != contract.PublicationPending || pub.RemoteID == "" {
		return pub, httpx.Fail(http.StatusConflict, "not_pending", fmt.Sprintf("This %s entry is not waiting on %s, so there is nothing to check. Reload the Publish screen.", name, name))
	}
	conn, ok := s.Connector(pub.Platform)
	if !ok {
		return pub, httpx.Fail(http.StatusConflict, "no_connector", fmt.Sprintf("This build of FormSocial cannot post to %s.", name))
	}
	post, v, err := s.loadVariant(ctx, pub.VariantID)
	if err != nil {
		return pub, err
	}
	_, accounts, err := s.services()
	if err != nil {
		return pub, err
	}
	acct, err := accounts.Get(ctx, pub.AccountID)
	var gone *httpx.Failure
	if errors.As(err, &gone) && gone.Status == http.StatusNotFound {
		pub.State, pub.Error = contract.PublicationFailed, fmt.Sprintf("The %s account this was sent with has been removed, so it cannot be checked. Look on %s before publishing again.", name, name)
		return s.settle(ctx, pub)
	}
	if err != nil {
		return pub, err
	}
	defer s.lockAccount(acct.ID)()
	if pub, err = s.Publication(ctx, id); err != nil || pub.State != contract.PublicationPending {
		return pub, err
	}
	cred, err := s.credential(ctx, describe(conn), acct)
	if err != nil {
		return pub, err
	}
	meta := map[string]string{}
	for k, val := range acct.Meta {
		meta[k] = val
	}
	meta[resumeKey] = pub.RemoteID
	if !publishable(post.Status) || v.UpdatedAt > pub.CreatedAt {
		meta[holdKey] = "1"
	}
	acct.Meta = meta
	req := contract.PublishRequest{Post: post, Variant: v, Account: acct, Credential: cred, HTTP: s.client()}
	if pub.AssetID != "" {
		if a, aerr := s.d.Services.Media.Get(ctx, pub.AssetID); aerr == nil {
			req.Asset = &a
			if path, perr := s.d.Services.Media.Path(ctx, a.ID); perr == nil {
				req.AssetPath = path
			}
		}
	}
	req.PublicLink = s.linkFor(req.Asset, name)
	res, cerr := conn.Publish(ctx, req)
	bg := context.WithoutCancel(ctx)
	if len(res.Credential) > 0 {
		if err := accounts.SetCredential(bg, acct.ID, mergeCredential(cred, res.Credential)); err != nil {
			s.d.Log.Warn("could not store a refreshed credential", "account", acct.ID, "err", err)
		}
	}
	if cerr != nil {
		if isAuthFailure(cerr) {
			_, _ = accounts.SetState(bg, acct.ID, "expired")
			return pub, httpx.Fail(http.StatusConflict, "expired", fmt.Sprintf("%s The %s account %s is now marked expired. Connect it again under Accounts, then press Check again.", strings.TrimSpace(cerr.Error()), name, handleOf(acct)))
		}
		if isFinal(cerr) {
			pub.State, pub.Error = contract.PublicationFailed, strings.TrimSpace(cerr.Error())
			return s.settle(ctx, pub)
		}
		if strings.Contains(cerr.Error(), contract.MayHavePosted) {
			return pub, httpx.Fail(http.StatusBadGateway, "platform", fmt.Sprintf("%s Press Check to ask %s what became of it.", strings.TrimSpace(cerr.Error()), name))
		}
		return pub, httpx.Fail(http.StatusBadGateway, "platform", fmt.Sprintf("%s could not be asked: %s Press Check again in a minute.", name, strings.TrimSpace(cerr.Error())))
	}
	switch res.State {
	case contract.PublicationPending:
		return pub, nil
	case contract.PublicationFailed:
		pub.State = contract.PublicationFailed
		pub.Error = res.Note
		if pub.Error == "" {
			pub.Error = fmt.Sprintf("%s refused the post. Check the text and the file, then publish again.", name)
		}
	default:
		pub.State, pub.RemoteID, pub.RemoteURL, pub.Note = contract.PublicationPublished, res.RemoteID, res.RemoteURL, res.Note
		if err := s.markVariant(bg, v.ID, res); err != nil {
			pub.Note = joinNote(pub.Note, "It was posted, but FormSocial could not mark the platform text as published: "+err.Error())
		}
	}
	return s.settle(ctx, pub)
}

func (s *Service) recentRoute(w http.ResponseWriter, r *http.Request) error {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Recent(r.Context(), limit)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"publications": list})
	return nil
}

func (s *Service) postedRoute(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		URL string `json:"url"`
	}
	if err := s.mayPublish(r.Context()); err != nil {
		return err
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := s.Posted(r.Context(), r.PathValue("id"), in.URL)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) resumeRoute(w http.ResponseWriter, r *http.Request) error {
	if err := s.mayPublish(r.Context()); err != nil {
		return err
	}
	p, err := s.Resume(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}
