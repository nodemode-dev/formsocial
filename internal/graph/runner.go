package graph

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func (s *Service) resume(runID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing.Load() {
		return
	}
	if r := s.runners[runID]; r != nil {
		r.poke()
		return
	}
	ctx, cancel := context.WithCancel(s.root)
	r := &runner{id: runID, ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), active: map[string]bool{}}
	s.runners[runID] = r
	s.wg.Add(1)
	go s.drive(r)
}

func (s *Service) leave(r *runner) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-r.wake:
		return false
	default:
	}
	delete(s.runners, r.id)
	r.cancel()
	return true
}

func (s *Service) drop(r *runner) {
	s.mu.Lock()
	if s.runners[r.id] == r {
		delete(s.runners, r.id)
	}
	s.mu.Unlock()
	r.cancel()
}

func (s *Service) drive(r *runner) {
	defer s.wg.Done()
	bg := context.Background()
	spins := 0
	for {
		if s.closing.Load() {
			return
		}
		st, err := s.load(bg, r.id)
		if err != nil {
			s.d.Log.Error("recipe run could not load", "run", r.id, "err", err)
			if s.leave(r) {
				return
			}
			continue
		}
		if st.run.Status != "running" && st.run.Status != "waiting" {
			if s.leave(r) {
				return
			}
			continue
		}
		s.plan(r, st)
		if r.busy() > 0 {
			select {
			case <-r.wake:
			case <-r.ctx.Done():
				s.drop(r)
				return
			}
			spins = 0
			continue
		}
		if st, err = s.load(bg, r.id); err != nil {
			continue
		}
		parked := 0
		for _, row := range st.rows {
			if row.Status == "running" {
				parked++
			}
		}
		pending := 0
		for _, row := range st.rows {
			if row.Status == "pending" {
				pending++
			}
		}
		switch {
		case pending > 0 && parked == 0 && spins < 100:
			spins++
			continue
		case pending > 0 && parked == 0:
			for _, row := range st.rows {
				if row.Status == "pending" {
					s.skip(row.ID, "Not run because it could not be started.")
				}
			}
			continue
		case parked > 0:
			s.setRunStatus(r.id, "waiting")
		default:
			s.finish(st)
		}
		if s.leave(r) {
			return
		}
	}
}

func (s *Service) failedStop(st *runState) (string, bool) {
	for _, row := range st.rows {
		if row.Status != "failed" {
			continue
		}
		if step, ok := st.step(row.StepID); ok && step.OnFail == "continue" {
			continue
		}
		return row.StepID, true
	}
	return "", false
}

func satisfied(st *runState, need string) (ok, blocked bool) {
	row, found := st.row(need)
	if !found {
		return false, true
	}
	switch row.Status {
	case "done":
		return true, false
	case "skipped":
		return row.Error == "", row.Error != ""
	case "failed":
		step, _ := st.step(need)
		return step.OnFail == "continue", step.OnFail != "continue"
	}
	return false, false
}

func (s *Service) plan(r *runner, st *runState) {
	if failed, stop := s.failedStop(st); stop {
		for _, row := range st.rows {
			if row.Status == "pending" {
				s.skip(row.ID, fmt.Sprintf("Not run because step %q failed.", failed))
			}
		}
		return
	}
	for _, row := range st.rows {
		if row.Status != "pending" {
			continue
		}
		step, ok := st.step(row.StepID)
		if !ok {
			s.skip(row.ID, "Not run because the recipe no longer has this step.")
			continue
		}
		ready, blocked := true, ""
		for _, n := range step.Needs {
			ok, bad := satisfied(st, n)
			if bad {
				blocked = n
			}
			ready = ready && ok
		}
		if blocked != "" {
			s.skip(row.ID, fmt.Sprintf("Not run because step %q did not finish.", blocked))
			continue
		}
		if !ready || r.busy() >= maxParallel {
			continue
		}
		s.launch(r, st, row, step)
	}
}

func (s *Service) skip(rowID, why string) {
	_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE run_steps SET status = 'skipped', error = ?, finished_at = ? WHERE id = ? AND status = 'pending'`, why, store.Now(), rowID)
}

func (s *Service) setRunStatus(id, status string) {
	res, err := s.d.Store.Write.ExecContext(context.Background(), `UPDATE runs SET status = ? WHERE id = ? AND status IN ('running','waiting') AND status <> ?`, status, id, status)
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			s.tellRun(id)
		}
	}
}

func (s *Service) launch(r *runner, st *runState, row contract.RunStep, step contract.RecipeStep) {
	bg := context.Background()
	sc := s.scope(bg, st)
	input := map[string]string{}
	for k, v := range step.With {
		input[k] = fill(v, sc)
	}
	now := store.Now()
	if w, has := step.With["when"]; has && w != "" && !truthy(input["when"]) {
		out := jsonText(map[string]any{"skipped": fmt.Sprintf("Skipped: the when field came out as %q.", input["when"])})
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE run_steps SET status = 'skipped', input = ?, output = ?, error = '', started_at = ?, finished_at = ? WHERE id = ? AND status = 'pending'`, jsonText(input), out, now, now, row.ID)
		s.tellRun(st.run.ID)
		return
	}
	res, err := s.d.Store.Write.ExecContext(bg, `UPDATE run_steps SET status = 'running', input = ?, output = '{}', error = '', attempts = attempts + 1, started_at = ?, finished_at = 0 WHERE id = ? AND status = 'pending'`, jsonText(input), now, row.ID)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	if st.run.Status == "waiting" {
		s.setRunStatus(st.run.ID, "running")
		st.run.Status = "running"
	}
	r.mu.Lock()
	r.active[row.ID] = true
	r.mu.Unlock()
	s.tellRun(st.run.ID)
	s.wg.Add(1)
	go s.runStep(r, st, row, step, input)
}

func (s *Service) runStep(r *runner, st *runState, row contract.RunStep, step contract.RecipeStep, input map[string]string) {
	defer s.wg.Done()
	defer func() {
		r.mu.Lock()
		delete(r.active, row.ID)
		r.mu.Unlock()
		r.poke()
	}()
	bg := context.Background()
	ctx := contract.WithPrincipal(r.ctx, st.rc.By)
	ctx = withChain(ctx, append(append([]string{}, st.rc.Chain...), st.run.RecipeID))
	extra, _ := retries(step.OnFail)
	for try := 0; ; try++ {
		out, err := s.exec(ctx, &stepEnv{st: st, step: step, row: row, with: input})
		if s.closing.Load() {
			return
		}
		if errors.Is(err, errParked) {
			s.park(st.run.ID, row.ID, out)
			return
		}
		if err == nil || try >= extra || r.ctx.Err() != nil || strings.Contains(err.Error(), contract.MayHavePosted) {
			s.settle(st.run.ID, row.ID, out, err)
			return
		}
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE run_steps SET error = ?, output = ? WHERE id = ? AND status = 'running'`, fmt.Sprintf("Try %d failed: %s Trying again.", try+1, err.Error()), jsonText(out), row.ID)
		s.tellRun(st.run.ID)
		select {
		case <-time.After(s.backoff * time.Duration(try+1)):
		case <-r.ctx.Done():
			s.settle(st.run.ID, row.ID, out, err)
			return
		}
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE run_steps SET attempts = attempts + 1 WHERE id = ? AND status = 'running'`, row.ID)
	}
}

func (s *Service) settle(runID, rowID string, out map[string]any, err error) {
	status, msg := "done", ""
	if err != nil {
		status, msg = "failed", err.Error()
		if errors.Is(err, context.Canceled) {
			msg = "The step was stopped."
		}
	}
	if out == nil {
		out = map[string]any{}
	}
	_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE run_steps SET status = ?, output = ?, error = ?, finished_at = ? WHERE id = ? AND status = 'running'`, status, jsonText(out), msg, store.Now(), rowID)
	s.tellRun(runID)
}

func (s *Service) finish(st *runState) {
	status, failed, why := "done", "", ""
	for _, row := range st.rows {
		if row.Status == "failed" {
			status = "failed"
			if failed == "" {
				failed, why = row.StepID, row.Error
			}
		}
	}
	res, err := s.d.Store.Write.ExecContext(context.Background(), `UPDATE runs SET status = ?, finished_at = ? WHERE id = ? AND status IN ('running','waiting')`, status, store.Now(), st.run.ID)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	s.tellRun(st.run.ID)
	s.emitFinished(st.run.ID, failed, why)
}

type chainKey struct{}

func withChain(ctx context.Context, chain []string) context.Context {
	return context.WithValue(ctx, chainKey{}, append([]string(nil), chain...))
}
