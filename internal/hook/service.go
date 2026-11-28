package hook

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	SettingAllowPrivate = "hooks.allow_private"
	maxAttempts         = 8
	disableAfter        = 100
	sendTimeout         = 10 * time.Second
	responseLimit       = 4 << 10
	inboundLimit        = 1 << 20
	storedPayload       = 64 << 10
	listedPayload       = 4 << 10
	signatureTolerance  = 5 * time.Minute
	keepDeliveries      = 30 * 24 * time.Hour
	leaseFor            = 60 * time.Second
	perHookPerMinute    = 60
	globalPerMinute     = 600
	sendersAtOnce       = 4
	testEvent           = "hook.test"
)

var backoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour}

type Service struct {
	d       *app.Deps
	log     *slog.Logger
	strict  *http.Client
	open    *http.Client
	limit   *limiter
	wake    chan struct{}
	mu      sync.Mutex
	recv    []func(ctx context.Context, hook contract.HookIn, event string, payload []byte)
	stop    context.CancelFunc
	done    chan struct{}
	senders sync.WaitGroup
	slots   chan struct{}
}

func New(d *app.Deps) (*Service, error) {
	return &Service{
		d:      d,
		log:    d.Log,
		strict: newClient(false),
		open:   newClient(true),
		limit:  newLimiter(),
		wake:   make(chan struct{}, 1),
		slots:  make(chan struct{}, sendersAtOnce),
	}, nil
}

func (s *Service) OnReceive(fn func(ctx context.Context, hook contract.HookIn, event string, payload []byte)) {
	s.mu.Lock()
	s.recv = append(s.recv, fn)
	s.mu.Unlock()
}

func (s *Service) publish(what string, v map[string]any) {
	if s.d.Services == nil || s.d.Services.Events == nil {
		return
	}
	v["what"] = what
	s.d.Services.Events.Publish(contract.TopicHook, v)
}

func (s *Service) allowPrivate(ctx context.Context) bool {
	if s.d.Services == nil || s.d.Services.Settings == nil {
		return false
	}
	v, err := s.d.Services.Settings.Get(ctx, SettingAllowPrivate)
	return err == nil && strings.EqualFold(strings.TrimSpace(v), "on")
}

func (s *Service) secret(ctx context.Context, name string) (string, bool, error) {
	if name == "" {
		return "", false, nil
	}
	v, found, err := s.d.Services.Secrets.Get(ctx, name)
	if err != nil || !found || v == "" {
		return "", false, err
	}
	return v, true, nil
}

func (s *Service) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) baseURL(r *http.Request) string {
	if s.d.Config.PublicURL != "" {
		return s.d.Config.PublicURL
	}
	if r != nil && r.Host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + r.Host
	}
	return "http://" + s.d.Config.Addr
}
