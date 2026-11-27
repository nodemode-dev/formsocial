package events

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type message struct {
	topic string
	body  []byte
}

type Hub struct {
	mu   sync.Mutex
	subs map[chan message]struct{}
}

func New() *Hub { return &Hub{subs: map[chan message]struct{}{}} }

func (h *Hub) Publish(topic string, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- message{topic: topic, body: body}:
		default:
		}
	}
}

func (h *Hub) subscribe() chan message {
	ch := make(chan message, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) leave(ch chan message) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

type module struct{ h *Hub }

func Module(h *Hub) app.Module { return module{h: h} }

func (module) ID() string { return "events" }

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	r.Handle("GET "+contract.RouteEvents, d.Services.Auth.Require(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			httpx.Error(w, http.StatusInternalServerError, "no_stream", "this connection cannot stream")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		ch := m.h.subscribe()
		defer m.h.leave(ch)
		fmt.Fprint(w, ": open\n\n")
		flusher.Flush()
		beat := time.NewTicker(25 * time.Second)
		defer beat.Stop()
		for {
			select {
			case <-req.Context().Done():
				return
			case <-beat.C:
				fmt.Fprint(w, ": beat\n\n")
			case msg := <-ch:
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.topic, msg.body)
			}
			flusher.Flush()
		}
	})))
	return nil
}
