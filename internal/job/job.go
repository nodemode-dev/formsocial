package job

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type lane struct {
	handler contract.JobHandler
	slots   chan struct{}
	dropped func(contract.Job)
}

type Queue struct {
	st      *store.Store
	events  contract.Events
	mu      sync.Mutex
	lanes   map[string]*lane
	cancels map[string]context.CancelFunc
	root    context.Context
	stop    context.CancelFunc
	wg      sync.WaitGroup
}

func New(st *store.Store, ev contract.Events) *Queue {
	root, stop := context.WithCancel(context.Background())
	return &Queue{st: st, events: ev, lanes: map[string]*lane{}, cancels: map[string]context.CancelFunc{}, root: root, stop: stop}
}

func (q *Queue) Recover(ctx context.Context) error {
	_, err := q.st.Write.ExecContext(ctx, `UPDATE jobs SET status = 'failed', error = 'the server stopped while this was running', finished_at = ? WHERE status IN ('queued','running')`, store.Now())
	return err
}

func (q *Queue) Register(kind string, parallel int, handler contract.JobHandler) {
	if parallel < 1 {
		parallel = 1
	}
	q.mu.Lock()
	q.lanes[kind] = &lane{handler: handler, slots: make(chan struct{}, parallel)}
	q.mu.Unlock()
}

func (q *Queue) OnDrop(kind string, dropped func(contract.Job)) {
	q.mu.Lock()
	if ln := q.lanes[kind]; ln != nil {
		ln.dropped = dropped
	}
	q.mu.Unlock()
}

const columns = `id, kind, payload, status, progress, note, result, error, created_by, created_at, started_at, finished_at`

func scan(row interface{ Scan(...any) error }) (contract.Job, error) {
	var j contract.Job
	err := row.Scan(&j.ID, &j.Kind, &j.Payload, &j.Status, &j.Progress, &j.Note, &j.Result, &j.Error, &j.CreatedBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	return j, err
}

func (q *Queue) Get(ctx context.Context, id string) (contract.Job, error) {
	j, err := scan(q.st.Read.QueryRowContext(ctx, `SELECT `+columns+` FROM jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, httpx.Fail(http.StatusNotFound, "not_found", "no such job")
	}
	return j, err
}

func (q *Queue) tell(id string) {
	if j, err := q.Get(context.Background(), id); err == nil {
		q.events.Publish(contract.TopicJob, j)
	}
}

func (q *Queue) Enqueue(ctx context.Context, kind string, payload any) (contract.Job, error) {
	q.mu.Lock()
	ln := q.lanes[kind]
	q.mu.Unlock()
	if ln == nil {
		return contract.Job{}, fmt.Errorf("no handler is registered for job kind %q", kind)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return contract.Job{}, err
	}
	id := store.NewID()
	by := ""
	if p := contract.PrincipalFrom(ctx); p != nil {
		by = p.UserID
	}
	if _, err := q.st.Write.ExecContext(ctx, `INSERT INTO jobs (id, kind, payload, created_by, created_at) VALUES (?, ?, ?, ?, ?)`, id, kind, string(body), by, store.Now()); err != nil {
		return contract.Job{}, err
	}
	run, cancel := context.WithCancel(q.root)
	if p := contract.PrincipalFrom(ctx); p != nil {
		run = contract.WithPrincipal(run, p)
	}
	q.mu.Lock()
	q.cancels[id] = cancel
	q.mu.Unlock()
	q.wg.Add(1)
	go q.work(run, cancel, ln, id)
	q.tell(id)
	return q.Get(ctx, id)
}

func (q *Queue) work(ctx context.Context, cancel context.CancelFunc, ln *lane, id string) {
	defer q.wg.Done()
	defer func() {
		cancel()
		q.mu.Lock()
		delete(q.cancels, id)
		q.mu.Unlock()
	}()
	select {
	case ln.slots <- struct{}{}:
		defer func() { <-ln.slots }()
	case <-ctx.Done():
		q.finish(id, nil, ctx.Err())
		if ln.dropped != nil {
			if j, err := q.Get(context.Background(), id); err == nil {
				ln.dropped(j)
			}
		}
		return
	}
	bg := context.Background()
	if _, err := q.st.Write.ExecContext(bg, `UPDATE jobs SET status = 'running', started_at = ? WHERE id = ? AND status = 'queued'`, store.Now(), id); err != nil {
		return
	}
	q.tell(id)
	j, err := q.Get(bg, id)
	if err != nil {
		return
	}
	report := func(progress float64, note string) {
		_, _ = q.st.Write.ExecContext(bg, `UPDATE jobs SET progress = ?, note = ? WHERE id = ?`, progress, note, id)
		q.tell(id)
	}
	var result any
	func() {
		defer func() {
			if v := recover(); v != nil {
				err = fmt.Errorf("the job stopped unexpectedly: %v", v)
			}
		}()
		result, err = ln.handler(ctx, j, report)
	}()
	q.finish(id, result, err)
}

func (q *Queue) finish(id string, result any, err error) {
	bg := context.Background()
	status, message, body := "done", "", "{}"
	switch {
	case errors.Is(err, context.Canceled):
		status, message = "cancelled", "cancelled"
	case err != nil:
		status, message = "failed", err.Error()
	default:
		if raw, merr := json.Marshal(result); merr == nil && result != nil {
			body = string(raw)
		}
	}
	progress := 0.0
	if status == "done" {
		progress = 1
	}
	_, _ = q.st.Write.ExecContext(bg, `UPDATE jobs SET status = ?, error = ?, result = ?, progress = MAX(progress, ?), finished_at = ? WHERE id = ?`, status, message, body, progress, store.Now(), id)
	q.tell(id)
}

func (q *Queue) Cancel(ctx context.Context, id string) error {
	q.mu.Lock()
	cancel := q.cancels[id]
	q.mu.Unlock()
	if cancel == nil {
		return httpx.Fail(http.StatusConflict, "not_running", "that job is not running")
	}
	cancel()
	return nil
}

func (q *Queue) Stop() {
	q.stop()
	q.wg.Wait()
}

type module struct{ q *Queue }

func Module(q *Queue) app.Module { return module{q: q} }

func (module) ID() string { return "jobs" }

func (m module) Stop() { m.q.Stop() }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	need := d.Services.Auth.Require
	r.Handle("GET "+contract.RouteJobs, need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		rows, err := m.q.st.Read.QueryContext(req.Context(), `SELECT `+columns+` FROM jobs ORDER BY created_at DESC LIMIT 100`)
		if err != nil {
			return err
		}
		defer rows.Close()
		list := []contract.Job{}
		for rows.Next() {
			j, err := scan(rows)
			if err != nil {
				return err
			}
			list = append(list, j)
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"jobs": list})
		return rows.Err()
	})))
	r.Handle("GET "+contract.RouteJobs+"/{id}", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		j, err := m.q.Get(req.Context(), req.PathValue("id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, j)
		return nil
	})))
	r.Handle("POST "+contract.RouteJobs+"/{id}/cancel", need(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		if err := m.q.Cancel(req.Context(), req.PathValue("id")); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})))
	return nil
}
