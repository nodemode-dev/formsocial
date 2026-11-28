package hook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type verdict struct {
	status int
	code   string
	text   string
	note   string
}

func refuse(status int, code, text, note string) *verdict {
	return &verdict{status: status, code: code, text: text, note: note}
}

func verifyGeneric(secret string, header string, body []byte, now time.Time) (string, *verdict) {
	if header == "" {
		return "", refuse(http.StatusUnauthorized, "no_signature", "The call has no X-FormSocial-Signature header. Sign it with the hook secret.", "no signature header")
	}
	var ts int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return "", refuse(http.StatusUnauthorized, "bad_signature", "The signature header is not in the form t=<seconds>,v1=<hex>.", "signature header is malformed")
	}
	if d := now.Sub(time.Unix(ts, 0)); d > signatureTolerance || d < -signatureTolerance {
		return "", refuse(http.StatusUnauthorized, "stale_signature", "The signature time is more than 5 minutes away from now. Check the clock on the sending side and send again.", "signature time is outside 5 minutes")
	}
	want, _ := hex.DecodeString(sign(secret, ts, body))
	for _, sig := range sigs {
		got, err := hex.DecodeString(sig)
		if err == nil && hmac.Equal(got, want) {
			return sig, nil
		}
	}
	return "", refuse(http.StatusUnauthorized, "bad_signature", "The signature does not match. Check that the sender uses the secret shown when the hook was made.", "signature does not match")
}

func verifyGitHub(secret, header string, body []byte) (string, *verdict) {
	hexSig, ok := strings.CutPrefix(header, "sha256=")
	if header == "" || !ok {
		return "", refuse(http.StatusUnauthorized, "no_signature", "The call has no X-Hub-Signature-256 header. Set the secret on the GitHub webhook page.", "no X-Hub-Signature-256 header")
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	got, err := hex.DecodeString(hexSig)
	if err != nil || !hmac.Equal(got, m.Sum(nil)) {
		return "", refuse(http.StatusUnauthorized, "bad_signature", "The signature does not match. Check that the GitHub webhook uses the secret shown when the hook was made.", "signature does not match")
	}
	return hexSig, nil
}

func (s *Service) record(ctx context.Context, hookID, event, state string, code int, note string, payload []byte, dedupe string) (string, bool, error) {
	id := store.NewID()
	res, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO hook_deliveries (id, hook_id, direction, event, state, attempts, status_code, error, payload, dedupe, created_at) VALUES (?, ?, 'in', ?, ?, 1, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		id, hookID, clip(event, 100), state, code, note, clip(string(payload), storedPayload), dedupe, store.Now())
	if err != nil {
		return "", false, err
	}
	n, _ := res.RowsAffected()
	return id, n == 1, nil
}

func (s *Service) receive(w http.ResponseWriter, r *http.Request) error {
	ctx := context.WithoutCancel(r.Context())
	id := r.PathValue("id")
	if !s.limit.allow(id) {
		w.Header().Set("Retry-After", "60")
		return httpx.Fail(http.StatusTooManyRequests, "slow_down", "Too many calls to this address. Wait a minute and send again.")
	}
	h, err := s.inHook(ctx, id, s.baseURL(r))
	var f *httpx.Failure
	if errors.As(err, &f) && f.Status == http.StatusNotFound {
		return httpx.Fail(http.StatusNotFound, "not_found", "There is no hook at this address.")
	}
	if err != nil {
		return err
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, inboundLimit))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			_, _, _ = s.record(ctx, h.ID, "", "refused", http.StatusRequestEntityTooLarge, "body is larger than 1 MB", nil, "")
			return httpx.Fail(http.StatusRequestEntityTooLarge, "too_large", "The body is larger than 1 MB. Send less.")
		}
		return httpx.Fail(http.StatusBadRequest, "bad_body", "The body could not be read. Send it again.")
	}
	event, dedupe := "", ""
	if h.Kind == "github" {
		event, dedupe = r.Header.Get("X-GitHub-Event"), r.Header.Get("X-GitHub-Delivery")
	} else {
		event, dedupe = r.Header.Get("X-FormSocial-Event"), r.Header.Get("X-FormSocial-Delivery")
	}
	event = strings.TrimSpace(event)
	if event == "" {
		event = "message"
	}
	if !h.Enabled {
		_, _, _ = s.record(ctx, h.ID, event, "refused", http.StatusNotFound, "the hook is turned off", body, "")
		s.publishIn(h.HookIn)
		return httpx.Fail(http.StatusNotFound, "not_found", "There is no hook at this address.")
	}
	secret, found, err := s.secret(ctx, h.secretName)
	if err != nil {
		return err
	}
	var v *verdict
	var sig string
	switch {
	case !found:
		v = refuse(http.StatusUnauthorized, "no_secret", "This hook has no secret yet, so it refuses every call. Set a secret in FormSocial first.", "the hook has no secret")
	case h.Kind == "github":
		sig, v = verifyGitHub(secret, r.Header.Get("X-Hub-Signature-256"), body)
	default:
		sig, v = verifyGeneric(secret, r.Header.Get("X-FormSocial-Signature"), body, time.Now())
	}
	if v != nil {
		did, _, _ := s.record(ctx, h.ID, event, "refused", v.status, v.note, body, "")
		s.tellDelivery(ctx, did)
		return httpx.Fail(v.status, v.code, v.text)
	}
	if dedupe == "" {
		dedupe = "sig:" + sig
	}
	did, fresh, err := s.record(ctx, h.ID, event, "received", http.StatusAccepted, "", body, clip(dedupe, 200))
	if err != nil {
		return err
	}
	if !fresh {
		rid, _, _ := s.record(ctx, h.ID, event, "refused", http.StatusOK, "already received; ignored", nil, "")
		s.tellDelivery(ctx, rid)
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "note": "already received"})
		return nil
	}
	now := store.Now()
	_, _ = s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_in SET last_seen_at = ? WHERE id = ?`, now, h.ID)
	h.LastSeenAt = now
	httpx.JSON(w, http.StatusAccepted, map[string]any{"ok": true, "delivery_id": did})
	s.tellDelivery(ctx, did)
	s.publishIn(h.HookIn)
	s.dispatch(h.HookIn, event, did, body)
	return nil
}

func (s *Service) publishIn(h contract.HookIn) {
	s.publish("in", map[string]any{"hook": h})
}

func (s *Service) dispatch(h contract.HookIn, event, deliveryID string, body []byte) {
	s.mu.Lock()
	fns := append([]func(context.Context, contract.HookIn, string, []byte){}, s.recv...)
	s.mu.Unlock()
	for _, fn := range fns {
		go func(fn func(context.Context, contract.HookIn, string, []byte)) {
			defer func() {
				if v := recover(); v != nil {
					s.log.Error("hooks: a receiver stopped unexpectedly", "hook", h.ID, "value", v)
				}
			}()
			fn(context.Background(), h, event, append([]byte(nil), body...))
		}(fn)
	}
	if event == contract.EventHookReceived {
		return
	}
	data := map[string]any{"hook_id": h.ID, "hook_name": h.Name, "kind": h.Kind, "event": event, "delivery_id": deliveryID}
	if len(body) <= storedPayload && json.Valid(body) {
		data["payload"] = json.RawMessage(body)
	}
	go s.Emit(context.Background(), contract.EventHookReceived, data)
}
