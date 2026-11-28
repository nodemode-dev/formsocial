package graph

import (
	"context"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

var _ contract.Recipes = (*Service)(nil)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "graph" }

func (m module) Stop() { m.s.Stop() }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	ctx := context.Background()
	if err := s.seed(ctx); err != nil {
		return err
	}
	if err := s.boot(ctx); err != nil {
		return err
	}
	if h := d.Services.Hooks; h != nil {
		h.OnReceive(s.Receive)
	}
	s.mount(r)
	s.mounted.Store(true)
	s.wg.Add(1)
	go s.schedule()
	return nil
}

func (s *Service) schedule() {
	defer s.wg.Done()
	t := time.NewTicker(scheduleEvery)
	defer t.Stop()
	for {
		select {
		case <-s.root.Done():
			return
		case <-t.C:
			if _, err := s.CheckSchedule(s.root); err != nil && s.root.Err() == nil {
				s.d.Log.Warn("recipe scheduler check failed", "err", err)
			}
		}
	}
}

func (s *Service) StepKinds() []contract.StepKind { return stepKinds() }

func (s *Service) Triggers() []TriggerKind { return triggerList() }
