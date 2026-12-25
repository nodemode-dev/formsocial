package publish

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type checked struct {
	Account contract.Account `json:"account"`
	OK      bool             `json:"ok"`
	Handle  string           `json:"handle"`
	Message string           `json:"message"`
}

func (s *Service) CheckAccount(ctx context.Context, accountID string) (contract.Account, error) {
	c, err := s.check(ctx, accountID)
	if err != nil {
		return c.Account, err
	}
	if !c.OK {
		return c.Account, httpx.Fail(http.StatusConflict, "check_failed", c.Message)
	}
	return c.Account, nil
}

func (s *Service) check(ctx context.Context, accountID string) (checked, error) {
	_, accounts, err := s.services()
	if err != nil {
		return checked{}, err
	}
	a, err := accounts.Get(ctx, accountID)
	if err != nil {
		return checked{}, err
	}
	conn, ok := s.Connector(a.Platform)
	name := s.platformName(a.Platform)
	if !ok {
		return checked{Account: a}, httpx.Fail(http.StatusConflict, "no_connector", fmt.Sprintf("FormSocial cannot post to %s yet, so there is nothing to check.", name))
	}
	info := conn.Info()
	if info.Name == "" {
		info.Name = name
	}
	defer s.lockAccount(a.ID)()
	cred, err := s.credential(ctx, info, a)
	if err != nil {
		updated, serr := accounts.SetState(ctx, a.ID, "failed")
		if serr != nil {
			return checked{}, serr
		}
		return checked{Account: updated, Message: err.Error()}, nil
	}
	handle, fresh, cerr := conn.Check(ctx, a, cred, s.client())
	bg := context.WithoutCancel(ctx)
	if len(fresh) > 0 {
		if err := accounts.SetCredential(bg, a.ID, mergeCredential(cred, fresh)); err != nil {
			s.d.Log.Warn("could not store a refreshed credential", "account", a.ID, "err", err)
		}
	}
	state, msg := "ok", ""
	switch {
	case cerr != nil && isAuthFailure(cerr):
		state = "expired"
		msg = fmt.Sprintf("%s The %s account %s is marked expired. Connect it again.", strings.TrimSpace(cerr.Error()), info.Name, handleOf(a))
	case cerr != nil:
		state = "failed"
		msg = strings.TrimSpace(cerr.Error())
	}
	updated, err := accounts.SetState(bg, a.ID, state)
	if err != nil {
		return checked{}, err
	}
	if state == "ok" {
		handle = strings.TrimSpace(handle)
		if updated.Meta == nil {
			updated.Meta = map[string]string{}
		}
		if handle != "" {
			updated.Meta["reported_handle"] = handle
			if updated.Handle == "" {
				updated.Handle = handle
			}
		}
		if len(info.Fields) == 0 && !info.OAuth {
			msg = fmt.Sprintf("%s is posted to by hand, so there is no sign-in to check. FormSocial prepares the text and the file and you post them yourself.", info.Name)
		} else {
			msg = fmt.Sprintf("%s accepted the sign-in", info.Name)
			if handle != "" {
				msg += " for " + handle
			}
			msg += ". This account can post."
		}
		if handle != "" && a.Handle != "" && !sameHandle(handle, a.Handle) {
			msg += fmt.Sprintf(" %s says the account is %s, but it is saved as %s. Change the saved handle if that is wrong.", info.Name, handle, a.Handle)
		}
	}
	return checked{Account: updated, OK: state == "ok", Handle: handle, Message: msg}, nil
}

func sameHandle(a, b string) bool {
	norm := func(v string) string { return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v), "@")) }
	return norm(a) == norm(b)
}
