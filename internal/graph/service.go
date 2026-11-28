package graph

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	maxParallel   = 4
	maxChain      = 5
	scheduleEvery = 30 * time.Second
	jobPoll       = 400 * time.Millisecond
)

type Service struct {
	d       *app.Deps
	mu      sync.Mutex
	runners map[string]*runner
	timers  map[string]*time.Timer
	root    context.Context
	halt    context.CancelFunc
	wg      sync.WaitGroup
	closing atomic.Bool
	mounted atomic.Bool
	backoff time.Duration
}

func New(d *app.Deps) (*Service, error) {
	root, halt := context.WithCancel(context.Background())
	return &Service{
		d:       d,
		runners: map[string]*runner{},
		timers:  map[string]*time.Timer{},
		root:    root,
		halt:    halt,
		backoff: 2 * time.Second,
	}, nil
}

func (s *Service) Stop() {
	if s.closing.Swap(true) {
		return
	}
	s.mu.Lock()
	for id, t := range s.timers {
		t.Stop()
		delete(s.timers, id)
	}
	s.mu.Unlock()
	s.halt()
	s.wg.Wait()
}

func (s *Service) svc() *contract.Services { return s.d.Services }

type runner struct {
	id     string
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	mu     sync.Mutex
	active map[string]bool
}

func (r *runner) busy() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.active)
}

func (r *runner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
