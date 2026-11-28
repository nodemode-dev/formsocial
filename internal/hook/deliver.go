package hook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type envelope struct {
	ID        string `json:"id"`
	Event     string `json:"event"`
	CreatedAt int64  `json:"created_at"`
	Data      any    `json:"data"`
}

func sign(secret string, ts int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Service) queue(ctx context.Context, hookID, event string, data any, state string, nextAt int64) (string, []byte, error) {
	id := store.NewID()
	now := store.Now()
	body, err := json.Marshal(envelope{ID: id, Event: event, CreatedAt: now, Data: data})
	if err != nil {
		return "", nil, err
	}
	_, err = s.d.Store.Write.ExecContext(ctx, `INSERT INTO hook_deliveries (id, hook_id, direction, event, state, payload, created_at, next_at) VALUES (?, ?, 'out', ?, ?, ?, ?, ?)`, id, hookID, event, state, string(body), now, nextAt)
	return id, body, err
}

func (s *Service) Emit(ctx context.Context, event string, data any) {
	ctx = context.WithoutCancel(ctx)
	hooks, err := s.Outbound(ctx)
	if err != nil {
		s.log.Warn("hooks: cannot list hooks", "err", err)
		return
	}
	queued := false
	for _, h := range hooks {
		if !h.Enabled || !wants(h.Events, event) {
			continue
		}
		id, _, err := s.queue(ctx, h.ID, event, data, "queued", store.Now())
		if err != nil {
			s.log.Warn("hooks: cannot queue a delivery", "hook", h.ID, "event", event, "err", err)
			continue
		}
		queued = true
		s.tellDelivery(ctx, id)
	}
	if queued {
		s.poke()
	}
}

func (s *Service) Send(ctx context.Context, hookID, event string, data any) (contract.HookDelivery, error) {
	return s.sendNow(ctx, hookID, event, data, false)
}

func (s *Service) sendNow(ctx context.Context, hookID, event string, data any, evenIfOff bool) (contract.HookDelivery, error) {
	h, err := s.outHook(ctx, hookID)
	if err != nil {
		return contract.HookDelivery{}, err
	}
	if !h.Enabled && !evenIfOff {
		return contract.HookDelivery{}, httpx.Fail(http.StatusConflict, "hook_off", "The hook \""+h.Name+"\" is turned off. Turn it on, then try again.")
	}
	event = strings.TrimSpace(event)
	if event == "" {
		return contract.HookDelivery{}, httpx.Fail(http.StatusBadRequest, "bad_event", "Name the event to send.")
	}
	id, body, err := s.queue(ctx, h.ID, event, data, "queued", 0)
	if err != nil {
		return contract.HookDelivery{}, err
	}
	code, note, sendErr := s.attempt(ctx, h, id, event, body)
	state := "delivered"
	if sendErr != nil {
		state = "failed"
	}
	if _, err := s.d.Store.Write.ExecContext(context.WithoutCancel(ctx), `UPDATE hook_deliveries SET state = ?, attempts = 1, status_code = ?, error = ?, next_at = 0 WHERE id = ?`, state, code, note, id); err != nil {
		return contract.HookDelivery{}, err
	}
	s.tellDelivery(ctx, id)
	d, err := s.delivery(ctx, id)
	if err != nil {
		return d, err
	}
	if sendErr != nil {
		return d, httpx.Fail(http.StatusBadGateway, "hook_failed", "The hook \""+h.Name+"\" did not take the delivery: "+note+".")
	}
	return d, nil
}

func (s *Service) attempt(ctx context.Context, h outRow, deliveryID, event string, body []byte) (int, string, error) {
	secret, found, err := s.secret(ctx, h.secretName)
	if err != nil {
		return 0, "the hook secret cannot be opened", err
	}
	if !found {
		return 0, "the hook has no secret; set one first", fmt.Errorf("no secret")
	}
	allow := s.allowPrivate(ctx)
	u, err := checkURL(h.URL, allow)
	if err != nil {
		return 0, reason(err), err
	}
	client := s.strict
	if allow {
		client = s.open
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, reason(err), err
	}
	ts := time.Now().Unix()
	hd := req.Header
	hd.Set("Content-Type", "application/json")
	hd.Set("User-Agent", app.Name+"/"+app.Version)
	hd.Set("X-FormSocial-Event", event)
	hd.Set("X-FormSocial-Delivery", deliveryID)
	hd.Set("X-FormSocial-Signature", "t="+strconv.FormatInt(ts, 10)+",v1="+sign(secret, ts, body))
	res, err := client.Do(req)
	if err != nil {
		return 0, reason(err), err
	}
	snippet, _ := io.ReadAll(io.LimitReader(res.Body, responseLimit))
	res.Body.Close()
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res.StatusCode, "", nil
	}
	note := "the server answered " + strconv.Itoa(res.StatusCode)
	if t := strings.TrimSpace(string(snippet)); t != "" {
		note += ": " + clip(t, 300)
	}
	return res.StatusCode, note, fmt.Errorf("status %d", res.StatusCode)
}

func (s *Service) redeliver(ctx context.Context, deliveryID string) (contract.HookDelivery, error) {
	old, err := s.delivery(ctx, deliveryID)
	if err != nil {
		return old, err
	}
	if old.Direction != "out" {
		return contract.HookDelivery{}, httpx.Fail(http.StatusBadRequest, "not_outbound", "Only deliveries FormSocial sent can be sent again.")
	}
	if _, err := s.outHook(ctx, old.HookID); err != nil {
		return contract.HookDelivery{}, err
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(old.Payload), &env); err != nil || len(env.Data) == 0 {
		env.Data = json.RawMessage("null")
	}
	id, _, err := s.queue(ctx, old.HookID, old.Event, env.Data, "queued", store.Now())
	if err != nil {
		return contract.HookDelivery{}, err
	}
	s.tellDelivery(ctx, id)
	s.poke()
	return s.delivery(ctx, id)
}

func (s *Service) test(ctx context.Context, hookID string) (contract.HookDelivery, error) {
	data := map[string]any{"message": "This is a test from FormSocial. If you can read it, the hook works.", "hook_id": hookID}
	d, err := s.sendNow(ctx, hookID, testEvent, data, true)
	if err != nil && d.ID != "" {
		return d, nil
	}
	return d, err
}
