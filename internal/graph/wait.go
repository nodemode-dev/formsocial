package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	stoppedStep       = "The server stopped while this step was running. Retry the step to carry on."
	stoppedPublishing = "The server stopped while this post was going out. Check the platform before publishing again, in case it went out."
)

type parkNote struct {
	WaitingFor string `json:"waiting_for"`
	Until      int64  `json:"until"`
	HookID     string `json:"hook_id,omitempty"`
	Event      string `json:"event,omitempty"`
	Minutes    int    `json:"minutes"`
}

func parkOf(raw string) (parkNote, bool) {
	var p parkNote
	if json.Unmarshal([]byte(raw), &p) != nil || p.WaitingFor == "" {
		return p, false
	}
	return p, true
}

func (s *Service) park(runID, rowID string, out map[string]any) {
	res, err := s.d.Store.Write.ExecContext(context.Background(), `UPDATE run_steps SET output = ? WHERE id = ? AND status = 'running'`, jsonText(out), rowID)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	if p, ok := parkOf(jsonText(out)); ok {
		s.arm(runID, rowID, p)
	}
	s.tellRun(runID)
}

func (s *Service) arm(runID, rowID string, p parkNote) {
	if p.Until <= 0 {
		return
	}
	wait := time.Until(time.UnixMilli(p.Until))
	if wait < 0 {
		wait = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing.Load() {
		return
	}
	if old := s.timers[rowID]; old != nil {
		old.Stop()
	}
	s.timers[rowID] = time.AfterFunc(wait, func() {
		s.mu.Lock()
		delete(s.timers, rowID)
		s.mu.Unlock()
		if s.closing.Load() {
			return
		}
		if p.WaitingFor == "hook" {
			s.resolve(runID, rowID, "failed", map[string]any{"hook_id": p.HookID}, fmt.Sprintf("No call arrived on the incoming hook within %s. Check the sender, then retry this step.", minuteWords(p.Minutes)))
			return
		}
		s.resolve(runID, rowID, "done", map[string]any{"waited_minutes": p.Minutes}, "")
	})
}

func (s *Service) disarm(rowID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.timers[rowID]; t != nil {
		t.Stop()
		delete(s.timers, rowID)
	}
}

func (s *Service) resolve(runID, rowID, status string, out map[string]any, msg string) bool {
	bg := context.Background()
	res, err := s.d.Store.Write.ExecContext(bg, `UPDATE run_steps SET status = ?, output = ?, error = ?, finished_at = ? WHERE id = ? AND status = 'running'`, status, jsonText(out), msg, store.Now(), rowID)
	if err != nil {
		return false
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false
	}
	s.disarm(rowID)
	_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE runs SET status = 'running' WHERE id = ? AND status = 'waiting'`, runID)
	s.tellRun(runID)
	s.resume(runID)
	return true
}

func (s *Service) arrived(ctx context.Context, hookID, event string, payload map[string]string) int {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT rs.id, rs.run_id, rs.output FROM run_steps rs JOIN runs r ON r.id = rs.run_id
		WHERE rs.kind = 'wait_hook' AND rs.status = 'running' AND r.status IN ('running','waiting') ORDER BY r.started_at`)
	if err != nil {
		return 0
	}
	type hit struct{ run, row string }
	var hits []hit
	for rows.Next() {
		var rowID, runID, out string
		if rows.Scan(&rowID, &runID, &out) != nil {
			continue
		}
		p, ok := parkOf(out)
		if !ok || p.HookID != hookID || (p.Event != "" && p.Event != event) {
			continue
		}
		hits = append(hits, hit{runID, rowID})
	}
	rows.Close()
	count := 0
	for _, h := range hits {
		out := map[string]any{}
		for k, v := range payload {
			out[k] = v
		}
		if s.resolve(h.run, h.row, "done", out, "") {
			count++
		}
	}
	return count
}

func (s *Service) boot(ctx context.Context) error {
	now := store.Now()
	w := s.d.Store.Write
	if _, err := w.ExecContext(ctx, `UPDATE run_steps SET status = 'failed', error = CASE WHEN kind = 'publish' THEN ? ELSE ? END, finished_at = ?
		WHERE status = 'running' AND run_id IN (SELECT id FROM runs WHERE status = 'running')`, stoppedPublishing, stoppedStep, now); err != nil {
		return err
	}
	if _, err := w.ExecContext(ctx, `UPDATE run_steps SET status = 'skipped', error = 'Not run because the server stopped during this run.', finished_at = ?
		WHERE status = 'pending' AND run_id IN (SELECT id FROM runs WHERE status = 'running')`, now); err != nil {
		return err
	}
	if _, err := w.ExecContext(ctx, `UPDATE runs SET status = 'failed', finished_at = ?, context = json_set(context, '$.note', 'The server stopped while this run was going. Retry a failed step to carry on.') WHERE status = 'running'`, now); err != nil {
		return err
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT rs.id, rs.run_id, rs.output, rs.kind FROM run_steps rs JOIN runs r ON r.id = rs.run_id WHERE r.status = 'waiting' AND rs.status = 'running'`)
	if err != nil {
		return err
	}
	type parked struct {
		run, row string
		kind     string
		note     parkNote
		ok       bool
	}
	var list []parked
	waiting := map[string]bool{}
	for rows.Next() {
		var p parked
		var out string
		if err := rows.Scan(&p.row, &p.run, &out, &p.kind); err != nil {
			rows.Close()
			return err
		}
		p.note, p.ok = parkOf(out)
		list = append(list, p)
		waiting[p.run] = true
	}
	rows.Close()
	for _, p := range list {
		if !p.ok {
			why := stoppedStep
			if p.kind == "publish" {
				why = stoppedPublishing
			}
			s.resolve(p.run, p.row, "failed", nil, why)
			continue
		}
		s.arm(p.run, p.row, p.note)
	}
	more, err := s.d.Store.Read.QueryContext(ctx, `SELECT id FROM runs WHERE status = 'waiting'`)
	if err != nil {
		return err
	}
	for more.Next() {
		var id string
		if more.Scan(&id) == nil {
			waiting[id] = true
		}
	}
	more.Close()
	for id := range waiting {
		s.resume(id)
	}
	return nil
}

func minuteWords(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}
