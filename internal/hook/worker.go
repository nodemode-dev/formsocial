package hook

import (
	"context"
	"strconv"
	"time"

	"github.com/nodemode-dev/formsocial/internal/store"
)

func (s *Service) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.done = make(chan struct{})
	go s.run(ctx)
}

func (s *Service) Stop() {
	s.mu.Lock()
	cancel, done := s.stop, s.done
	s.stop = nil
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
	s.senders.Wait()
}

func (s *Service) run(ctx context.Context) {
	defer close(s.done)
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	var swept time.Time
	for {
		s.deliverDue(ctx)
		if time.Since(swept) > time.Hour {
			swept = time.Now()
			_, _ = s.d.Store.Write.ExecContext(ctx, `DELETE FROM hook_deliveries WHERE state <> 'queued' AND created_at < ?`, store.Now()-keepDeliveries.Milliseconds())
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

type due struct {
	id, hookID, event, payload string
	attempts                   int
	nextAt                     int64
}

func (s *Service) deliverDue(ctx context.Context) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT d.id, d.hook_id, d.event, d.payload, d.attempts, d.next_at FROM hook_deliveries d JOIN hooks_out h ON h.id = d.hook_id
		WHERE d.direction = 'out' AND d.state = 'queued' AND d.next_at > 0 AND d.next_at <= ? AND h.enabled = 1 ORDER BY d.next_at LIMIT 20`, store.Now())
	if err != nil {
		return
	}
	var list []due
	for rows.Next() {
		var j due
		if rows.Scan(&j.id, &j.hookID, &j.event, &j.payload, &j.attempts, &j.nextAt) == nil {
			list = append(list, j)
		}
	}
	rows.Close()
	for _, j := range list {
		res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE hook_deliveries SET next_at = ? WHERE id = ? AND state = 'queued' AND next_at = ?`, store.Now()+leaseFor.Milliseconds(), j.id, j.nextAt)
		if err != nil {
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			continue
		}
		select {
		case s.slots <- struct{}{}:
		case <-ctx.Done():
			_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE hook_deliveries SET next_at = ? WHERE id = ?`, j.nextAt, j.id)
			return
		}
		s.senders.Add(1)
		go func(j due) {
			defer s.senders.Done()
			defer func() { <-s.slots }()
			s.deliverOne(ctx, j)
		}(j)
	}
}

func (s *Service) deliverOne(ctx context.Context, j due) {
	bg := context.Background()
	h, err := s.outHook(bg, j.hookID)
	if err != nil {
		return
	}
	code, note, sendErr := s.attempt(ctx, h, j.id, j.event, []byte(j.payload))
	if ctx.Err() != nil {
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE hook_deliveries SET next_at = ? WHERE id = ?`, store.Now(), j.id)
		return
	}
	attempts := j.attempts + 1
	switch {
	case sendErr == nil:
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE hook_deliveries SET state = 'delivered', attempts = ?, status_code = ?, error = '', next_at = 0 WHERE id = ?`, attempts, code, j.id)
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE hooks_out SET failures = 0 WHERE id = ? AND failures <> 0`, j.hookID)
	case attempts >= maxAttempts:
		note = "gave up after " + strconv.Itoa(attempts) + " tries; last one: " + note
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE hook_deliveries SET state = 'failed', attempts = ?, status_code = ?, error = ?, next_at = 0 WHERE id = ?`, attempts, code, note, j.id)
		s.countFailure(bg, j.hookID, j.id)
	default:
		next := store.Now() + backoff[min(attempts-1, len(backoff)-1)].Milliseconds()
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE hook_deliveries SET attempts = ?, status_code = ?, error = ?, next_at = ? WHERE id = ?`, attempts, code, note, next, j.id)
	}
	s.tellDelivery(bg, j.id)
}

func (s *Service) countFailure(ctx context.Context, hookID, deliveryID string) {
	var n int
	if err := s.d.Store.Write.QueryRowContext(ctx, `UPDATE hooks_out SET failures = failures + 1 WHERE id = ? RETURNING failures`, hookID).Scan(&n); err != nil {
		return
	}
	if n < disableAfter {
		return
	}
	_, _ = s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_out SET enabled = 0 WHERE id = ?`, hookID)
	note := "FormSocial turned this hook off after " + strconv.Itoa(n) + " failed deliveries in a row. Check the address and the server behind it, then turn the hook back on."
	_, _ = s.d.Store.Write.ExecContext(ctx, `UPDATE hook_deliveries SET error = ? || ' ' || error WHERE id = ?`, note, deliveryID)
	s.log.Warn("hooks: turned a hook off after repeated failures", "hook", hookID, "failures", n)
	if h, err := s.outHook(ctx, hookID); err == nil {
		s.publish("out", map[string]any{"hook": h.HookOut, "note": note})
	}
}
