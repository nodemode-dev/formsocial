package graph

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func (s *Service) Cancel(ctx context.Context, runID string) (contract.Run, error) {
	st, err := s.load(ctx, runID)
	if err != nil {
		return contract.Run{}, err
	}
	if st.run.Status != "running" && st.run.Status != "waiting" {
		return st.run, httpx.Fail(http.StatusConflict, "finished", "This run has already finished, so there is nothing to cancel.")
	}
	now := store.Now()
	err = s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET status = 'cancelled', finished_at = ? WHERE id = ? AND status IN ('running','waiting')`, now, runID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE run_steps SET status = 'skipped', error = 'Stopped because the run was cancelled.', finished_at = ? WHERE run_id = ? AND status = 'running'`, now, runID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE run_steps SET status = 'skipped', error = 'Not run because the run was cancelled.', finished_at = ? WHERE run_id = ? AND status = 'pending'`, now, runID)
		return err
	})
	if err != nil {
		return contract.Run{}, err
	}
	for _, row := range st.rows {
		s.disarm(row.ID)
	}
	s.mu.Lock()
	r := s.runners[runID]
	s.mu.Unlock()
	if r != nil {
		r.cancel()
	}
	s.tellRun(runID)
	s.emitFinished(runID, "", "The run was cancelled.")
	return s.Run(ctx, runID)
}

func (s *Service) RetryStep(ctx context.Context, runID, stepID string) (contract.Run, error) {
	st, err := s.load(ctx, runID)
	if err != nil {
		return contract.Run{}, err
	}
	if st.run.Status == "running" || st.run.Status == "waiting" {
		return st.run, httpx.Fail(http.StatusConflict, "still_running", "This run is still going. Wait for it to finish, or cancel it, before you retry a step.")
	}
	if st.run.Status == "cancelled" {
		return st.run, httpx.Fail(http.StatusConflict, "cancelled", "This run was cancelled. Start the recipe again instead.")
	}
	var row contract.RunStep
	found := false
	for _, r := range st.rows {
		if r.StepID == stepID || r.ID == stepID {
			row, found = r, true
		}
	}
	if !found {
		return st.run, httpx.Fail(http.StatusNotFound, "no_step", "This run has no step with that id.")
	}
	if row.Status != "failed" {
		return st.run, httpx.Fail(http.StatusConflict, "not_failed", "Only a step that failed can be retried. This one is "+row.Status+".")
	}
	err = s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE run_steps SET status = 'pending', error = '', output = '{}', started_at = 0, finished_at = 0 WHERE id = ?`, row.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE run_steps SET status = 'pending', error = '', output = '{}', input = '{}', started_at = 0, finished_at = 0 WHERE run_id = ? AND status = 'skipped' AND error <> ''`, runID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE runs SET status = 'running', finished_at = 0, context = json_remove(context, '$.note') WHERE id = ?`, runID)
		return err
	})
	if err != nil {
		return contract.Run{}, err
	}
	s.tellRun(runID)
	s.resume(runID)
	return s.Run(ctx, runID)
}

func (s *Service) emitFinished(runID, failedStep, why string) {
	h := s.svc().Hooks
	if h == nil {
		return
	}
	st, err := s.load(context.Background(), runID)
	if err != nil {
		return
	}
	h.Emit(context.Background(), contract.EventRunFinished, map[string]any{
		"run_id": st.run.ID, "recipe_id": st.run.RecipeID, "recipe_name": st.rc.RecipeName, "post_id": st.run.PostID,
		"trigger": st.trig.Kind, "status": st.run.Status, "started_at": st.run.StartedAt, "finished_at": st.run.FinishedAt,
		"failed_step": failedStep, "error": why, "chain": append(append([]string{}, st.rc.Chain...), st.run.RecipeID),
	})
}

func (s *Service) Delete(ctx context.Context, id string) (contract.Recipe, bool, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return r, false, err
	}
	if r.Builtin {
		r, err = s.SetEnabled(ctx, id, false)
		return r, false, err
	}
	for _, run := range s.activeRuns(ctx, id) {
		_, _ = s.Cancel(ctx, run)
	}
	_, err = s.d.Store.Write.ExecContext(ctx, `DELETE FROM recipes WHERE id = ?`, id)
	return r, true, err
}
