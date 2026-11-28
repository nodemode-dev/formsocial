package hook

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type scanner interface{ Scan(...any) error }

const outCols = `id, name, url, secret_name, events, enabled, failures, created_at`

type outRow struct {
	contract.HookOut
	secretName string
}

func scanOut(row scanner) (outRow, error) {
	var h outRow
	var events string
	var enabled int
	if err := row.Scan(&h.ID, &h.Name, &h.URL, &h.secretName, &events, &enabled, &h.Failures, &h.CreatedAt); err != nil {
		return h, err
	}
	h.Enabled = enabled == 1
	h.SecretSet = h.secretName != ""
	_ = json.Unmarshal([]byte(events), &h.Events)
	if h.Events == nil {
		h.Events = []string{}
	}
	return h, nil
}

func (s *Service) outHook(ctx context.Context, id string) (outRow, error) {
	h, err := scanOut(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+outCols+` FROM hooks_out WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return h, notFound()
	}
	return h, err
}

func (s *Service) Outbound(ctx context.Context) ([]contract.HookOut, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+outCols+` FROM hooks_out ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.HookOut{}
	for rows.Next() {
		h, err := scanOut(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h.HookOut)
	}
	return out, rows.Err()
}

const inCols = `id, name, kind, secret_name, enabled, last_seen_at, created_at`

type inRow struct {
	contract.HookIn
	secretName string
}

func scanIn(row scanner, base string) (inRow, error) {
	var h inRow
	var enabled int
	if err := row.Scan(&h.ID, &h.Name, &h.Kind, &h.secretName, &enabled, &h.LastSeenAt, &h.CreatedAt); err != nil {
		return h, err
	}
	h.Enabled = enabled == 1
	h.SecretSet = h.secretName != ""
	h.URL = base + contract.RouteHookIn + "/" + h.ID
	return h, nil
}

func (s *Service) inHook(ctx context.Context, id, base string) (inRow, error) {
	h, err := scanIn(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+inCols+` FROM hooks_in WHERE id = ?`, id), base)
	if errors.Is(err, sql.ErrNoRows) {
		return h, notFound()
	}
	return h, err
}

func (s *Service) inbound(ctx context.Context, base string) ([]contract.HookIn, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+inCols+` FROM hooks_in ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.HookIn{}
	for rows.Next() {
		h, err := scanIn(rows, base)
		if err != nil {
			return nil, err
		}
		out = append(out, h.HookIn)
	}
	return out, rows.Err()
}

func (s *Service) Inbound(ctx context.Context) ([]contract.HookIn, error) {
	return s.inbound(ctx, s.baseURL(nil))
}

const deliveryCols = `id, hook_id, direction, event, state, attempts, status_code, error, payload, created_at, next_at`

func scanDelivery(row scanner) (contract.HookDelivery, error) {
	var d contract.HookDelivery
	err := row.Scan(&d.ID, &d.HookID, &d.Direction, &d.Event, &d.State, &d.Attempts, &d.StatusCode, &d.Error, &d.Payload, &d.CreatedAt, &d.NextAt)
	return d, err
}

func (s *Service) delivery(ctx context.Context, id string) (contract.HookDelivery, error) {
	d, err := scanDelivery(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+deliveryCols+` FROM hook_deliveries WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, notFoundDelivery()
	}
	return d, err
}

func (s *Service) deliveries(ctx context.Context, hookID, direction string, limit int) ([]contract.HookDelivery, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+deliveryCols+` FROM hook_deliveries WHERE hook_id = ? AND direction = ? ORDER BY created_at DESC, id DESC LIMIT ?`, hookID, direction, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.HookDelivery{}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		d.Payload = clip(d.Payload, listedPayload)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) tellDelivery(ctx context.Context, id string) {
	d, err := s.delivery(ctx, id)
	if err != nil {
		return
	}
	d.Payload = ""
	s.publish("delivery", map[string]any{"delivery": d})
}
