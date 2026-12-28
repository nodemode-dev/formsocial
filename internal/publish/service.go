package publish

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	JobKind        = "publish.variant"
	jobParallel    = 3
	SettingMembers = "publish.members"
	clientTimeout  = 60 * time.Second
	linkTTL        = 15 * 60
)

type Service struct {
	d     *app.Deps
	mu    sync.RWMutex
	conns map[string]contract.Connector
	order []string
	signs signIns
	locks sync.Map
}

func (s *Service) lockAccount(id string) func() {
	v, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

var _ contract.Publishing = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d, conns: map[string]contract.Connector{}}, nil
}

func (s *Service) Register(c contract.Connector) {
	if c == nil {
		return
	}
	p := strings.TrimSpace(c.Info().Platform)
	if p == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conns[p]; !ok {
		s.order = append(s.order, p)
	}
	s.conns[p] = c
}

func (s *Service) Connectors() []contract.ConnectorInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := append([]string(nil), s.order...)
	sort.Strings(names)
	out := make([]contract.ConnectorInfo, 0, len(names))
	for _, n := range names {
		out = append(out, describe(s.conns[n]))
	}
	return out
}

func describe(c contract.Connector) contract.ConnectorInfo {
	info := c.Info()
	if _, ok := c.(contract.OAuthConnector); ok {
		info.OAuth = true
	}
	if info.Aspects == nil {
		info.Aspects = []string{}
	}
	if info.Media == nil {
		info.Media = []string{}
	}
	if info.Fields == nil {
		info.Fields = []contract.CredentialField{}
	}
	if info.Unverified == nil {
		info.Unverified = []string{}
	}
	return info
}

func (s *Service) Connector(platform string) (contract.Connector, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.conns[platform]
	return c, ok
}

func (s *Service) platformName(platform string) string {
	if c, ok := s.Connector(platform); ok {
		if n := c.Info().Name; n != "" {
			return n
		}
	}
	if acc := s.d.Services.Accounts; acc != nil {
		for _, p := range acc.Platforms() {
			if p.ID == platform && p.Name != "" {
				return p.Name
			}
		}
	}
	return platform
}

func (s *Service) setting(ctx context.Context, name string) string {
	if st := s.d.Services.Settings; st != nil {
		if v, err := st.Get(ctx, name); err == nil {
			return strings.TrimSpace(strings.ToLower(v))
		}
	}
	return ""
}

func (s *Service) mayPublish(ctx context.Context) error {
	p := contract.PrincipalFrom(ctx)
	if p != nil && p.Via == "api" {
		switch s.setting(ctx, contract.SettingOutsideAgent) {
		case "allowed":
		case "blocked":
			return httpx.Fail(http.StatusForbidden, "outside_agents", "FormSocial does not let outside agents make changes. A person can allow it in Settings, Agents.")
		default:
			return httpx.Fail(http.StatusForbidden, "outside_agents", "FormSocial has not yet been told whether outside agents may make changes. A person can choose Allowed in Settings, Agents.")
		}
	}
	if p == nil || p.Role == "owner" {
		return nil
	}
	if s.setting(ctx, SettingMembers) == "on" {
		return nil
	}
	return httpx.Fail(http.StatusForbidden, "owner_only", "Only an owner can publish. Ask an owner to publish this, or to turn on publishing for members in the settings.")
}

func (s *Service) client() *http.Client {
	return &http.Client{Timeout: clientTimeout}
}

type authFailure interface{ Unauthorized() bool }

type authFailure2 interface{ AuthFailure() bool }

func isAuthFailure(err error) bool {
	if err == nil {
		return false
	}
	var a authFailure
	if errors.As(err, &a) && a.Unauthorized() {
		return true
	}
	var b authFailure2
	if errors.As(err, &b) && b.AuthFailure() {
		return true
	}
	var f *httpx.Failure
	if errors.As(err, &f) && (f.Status == http.StatusUnauthorized || f.Code == "unauthorized" || f.Code == "expired") {
		return true
	}
	return false
}

func isFinal(err error) bool {
	var f interface{ Final() bool }
	return errors.As(err, &f) && f.Final()
}

func (s *Service) services() (contract.Posts, contract.Accounts, error) {
	if s.d.Services.Posts == nil || s.d.Services.Accounts == nil {
		return nil, nil, httpx.Fail(http.StatusServiceUnavailable, "not_ready", "the posts or accounts part of FormSocial is not running")
	}
	return s.d.Services.Posts, s.d.Services.Accounts, nil
}
