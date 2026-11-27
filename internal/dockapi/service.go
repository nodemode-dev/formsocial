package dockapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/agentrun"
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type Service struct {
	d   *app.Deps
	run *agentrun.Service
}

func New(d *app.Deps) (*Service, error) {
	run, err := agentrun.New(d)
	if err != nil {
		return nil, err
	}
	return &Service{d: d, run: run}, nil
}

func (s *Service) Engine() *agentrun.Service { return s.run }

type module struct{ s *Service }

var (
	_ app.Module  = module{}
	_ app.Stopper = module{}
)

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "dockapi" }

func (m module) Stop() { m.s.run.Stop() }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	need := func(f httpx.Func) http.Handler { return d.Services.Auth.Require(httpx.Wrap(d.Log, f)) }
	owner := func(f httpx.Func) http.Handler { return d.Services.Auth.RequireOwner(httpx.Wrap(d.Log, f)) }
	s.mountDock(r, need, owner)
	s.mountTerminals(r, need)
	s.mountChats(r, need)
	return nil
}

func principal(r *http.Request) *contract.Principal { return contract.PrincipalFrom(r.Context()) }

type sse struct {
	mu   sync.Mutex
	w    http.ResponseWriter
	rc   *http.ResponseController
	gone bool
}

func openSSE(w http.ResponseWriter) *sse {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := &sse{w: w, rc: http.NewResponseController(w)}
	_ = out.rc.Flush()
	return out
}

func (e *sse) send(kind string, data any) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gone {
		return false
	}
	raw, _ := json.Marshal(data)
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", kind, raw); err != nil || e.rc.Flush() != nil {
		e.gone = true
		return false
	}
	return true
}

func (e *sse) ping() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gone {
		return false
	}
	if _, err := fmt.Fprint(e.w, ": keep-alive\n\n"); err != nil || e.rc.Flush() != nil {
		e.gone = true
	}
	return !e.gone
}

func (e *sse) stop() {
	e.mu.Lock()
	e.gone = true
	e.mu.Unlock()
}

func follow(w http.ResponseWriter, r *http.Request, ch *agentrun.Chat) error {
	sub, state := ch.Subscribe()
	defer ch.Unsubscribe(sub)
	out := openSSE(w)
	if !out.send("snapshot", state) {
		return nil
	}
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case ev := <-sub:
			if !out.send(ev.Kind, ev.Data) {
				return nil
			}
		case <-beat.C:
			if !out.ping() {
				return nil
			}
		}
	}
}

func stream(w http.ResponseWriter, r *http.Request, ch *agentrun.Chat, run func(agentrun.Emit)) {
	out := openSSE(w)
	done := make(chan struct{})
	go func() {
		run(func(kind string, data map[string]any) {
			ch.Fan(kind, data)
			out.send(kind, data)
		})
		close(done)
	}()
	select {
	case <-done:
	case <-r.Context().Done():
		out.stop()
	}
}

type chatInput struct {
	Text    string `json:"text"`
	Context string `json:"context"`
	Note    string `json:"note"`
	Model   string `json:"model"`
}

func (in chatInput) prompt() (string, string, error) {
	shown := strings.TrimSpace(in.Text)
	if shown == "" {
		return "", "", httpx.Fail(http.StatusBadRequest, "empty", "Type a message first.")
	}
	if c := strings.TrimSpace(in.Context); c != "" {
		return shown, shown + " (" + c + ")", nil
	}
	return shown, shown, nil
}
