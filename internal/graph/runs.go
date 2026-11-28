package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	runCols  = `id, recipe_id, COALESCE(post_id, ''), trigger, status, started_at, finished_at`
	stepCols = `id, run_id, position, step_id, kind, status, input, output, error, attempts, started_at, finished_at`
)

var errNoRun = httpx.Fail(http.StatusNotFound, "not_found", "No run has that id. It may have been deleted with its recipe.")

type triggerDoc struct {
	Kind    string            `json:"kind"`
	Payload map[string]string `json:"payload"`
}

type runContext struct {
	Graph      contract.RecipeGraph `json:"graph"`
	RecipeName string               `json:"recipe_name"`
	Chain      []string             `json:"chain"`
	By         *contract.Principal  `json:"by"`
	Note       string               `json:"note,omitempty"`
}

type runState struct {
	run  contract.Run
	trig triggerDoc
	rc   runContext
	rows []contract.RunStep
}

func (st *runState) step(id string) (contract.RecipeStep, bool) {
	for _, s := range st.rc.Graph.Steps {
		if s.ID == id {
			return s, true
		}
	}
	return contract.RecipeStep{}, false
}

func (st *runState) row(stepID string) (contract.RunStep, bool) {
	for _, r := range st.rows {
		if r.StepID == stepID {
			return r, true
		}
	}
	return contract.RunStep{}, false
}

func scanRun(row interface{ Scan(...any) error }) (contract.Run, error) {
	var r contract.Run
	err := row.Scan(&r.ID, &r.RecipeID, &r.PostID, &r.Trigger, &r.Status, &r.StartedAt, &r.FinishedAt)
	return r, err
}

func scanStep(row interface{ Scan(...any) error }) (contract.RunStep, error) {
	var s contract.RunStep
	err := row.Scan(&s.ID, &s.RunID, &s.Position, &s.StepID, &s.Kind, &s.Status, &s.Input, &s.Output, &s.Error, &s.Attempts, &s.StartedAt, &s.FinishedAt)
	return s, err
}

func (s *Service) steps(ctx context.Context, runID string) ([]contract.RunStep, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+stepCols+` FROM run_steps WHERE run_id = ? ORDER BY position`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.RunStep{}
	for rows.Next() {
		st, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) Run(ctx context.Context, id string) (contract.Run, error) {
	r, err := scanRun(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+runCols+` FROM runs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, errNoRun
	}
	if err != nil {
		return r, err
	}
	r.Steps, err = s.steps(ctx, id)
	return r, err
}

func (s *Service) load(ctx context.Context, id string) (*runState, error) {
	var raw string
	var r contract.Run
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT `+runCols+`, context FROM runs WHERE id = ?`, id).
		Scan(&r.ID, &r.RecipeID, &r.PostID, &r.Trigger, &r.Status, &r.StartedAt, &r.FinishedAt, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoRun
	}
	if err != nil {
		return nil, err
	}
	st := &runState{run: r}
	_ = json.Unmarshal([]byte(r.Trigger), &st.trig)
	_ = json.Unmarshal([]byte(raw), &st.rc)
	st.rc.Graph = tidy(st.rc.Graph)
	if st.trig.Payload == nil {
		st.trig.Payload = map[string]string{}
	}
	if st.rows, err = s.steps(ctx, id); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Service) Runs(ctx context.Context, recipeID, postID string, limit int) ([]contract.Run, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var where []string
	var args []any
	if recipeID != "" {
		where, args = append(where, "recipe_id = ?"), append(args, recipeID)
	}
	if postID != "" {
		where, args = append(where, "post_id = ?"), append(args, postID)
	}
	q := `SELECT ` + runCols + ` FROM runs`
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, " AND ")
	}
	q += ` ORDER BY started_at DESC, id LIMIT ?`
	rows, err := s.d.Store.Read.QueryContext(ctx, q, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) activeRuns(ctx context.Context, recipeID string) []string {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id FROM runs WHERE recipe_id = ? AND status IN ('running','waiting')`, recipeID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func outputMap(raw string) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &m)
	return m
}

func jsonText(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func jsonUnmarshal(raw string, into any) error { return json.Unmarshal([]byte(raw), into) }

func (s *Service) tellRun(id string) {
	ev := s.svc().Events
	if ev == nil {
		return
	}
	if run, err := s.Run(context.Background(), id); err == nil {
		ev.Publish(contract.TopicRun, run)
	}
}

func (s *Service) post(ctx context.Context, id string) *contract.Post {
	if id == "" || s.svc().Posts == nil {
		return nil
	}
	p, err := s.svc().Posts.Get(ctx, id)
	if err != nil {
		return nil
	}
	return &p
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

type outcome struct {
	Platform  string `json:"platform"`
	State     string `json:"state"`
	Note      string `json:"note,omitempty"`
	Error     string `json:"error,omitempty"`
	RemoteURL string `json:"remote_url,omitempty"`
	OpenURL   string `json:"open_url,omitempty"`
	JobID     string `json:"job_id,omitempty"`
}
