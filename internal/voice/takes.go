package voice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type spend struct {
	Kind      string
	Credits   int64
	RequestID string
}

const takeColumns = `id, kind, COALESCE(script_id, ''), beat_id, COALESCE(post_id, ''), COALESCE(asset_id, ''), prompt, voice_id, model_id, alignment, duration_ms, window_ms, overrun_ms, request_id, cost_credits, status, error, COALESCE(created_by, ''), created_at`

func scanTake(row interface{ Scan(...any) error }) (contract.Take, error) {
	var t contract.Take
	var align string
	err := row.Scan(&t.ID, &t.Kind, &t.ScriptID, &t.BeatID, &t.PostID, &t.AssetID, &t.Prompt, &t.VoiceID, &t.ModelID, &align, &t.DurationMS, &t.WindowMS, &t.OverrunMS, &t.RequestID, &t.Credits, &t.Status, &t.Error, &t.CreatedBy, &t.CreatedAt)
	if err != nil {
		return t, err
	}
	if align != "" {
		_ = json.Unmarshal([]byte(align), &t.Alignment)
	}
	return t, nil
}

func (s *Service) saveTake(ctx context.Context, t contract.Take, params any, spent []spend) (contract.Take, error) {
	if t.ID == "" {
		t.ID = store.NewID()
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = store.Now()
	}
	if t.CreatedBy == "" {
		t.CreatedBy = userID(ctx)
	}
	align := ""
	if len(t.Alignment) > 0 {
		raw, err := json.Marshal(t.Alignment)
		if err != nil {
			return t, err
		}
		align = string(raw)
	}
	p := "{}"
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return t, err
		}
		p = string(raw)
	}
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO takes (id, kind, script_id, beat_id, post_id, asset_id, prompt, voice_id, model_id, params, alignment, duration_ms, window_ms, overrun_ms, request_id, cost_credits, status, error, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.Kind, nullable(t.ScriptID), t.BeatID, nullable(t.PostID), nullable(t.AssetID), t.Prompt, t.VoiceID, t.ModelID, p, align, t.DurationMS, t.WindowMS, t.OverrunMS, t.RequestID, t.Credits, t.Status, t.Error, nullable(t.CreatedBy), t.CreatedAt)
		if err != nil {
			return err
		}
		for _, sp := range spent {
			if _, err := tx.ExecContext(ctx, `INSERT INTO usage_ledger (id, provider, kind, take_id, credits, request_id, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				store.NewID(), provider, sp.Kind, t.ID, sp.Credits, sp.RequestID, t.CreatedBy, store.Now()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	s.publish(t)
	return t, nil
}

func (s *Service) Takes(ctx context.Context, scriptID, postID, kind string) ([]contract.Take, error) {
	var where []string
	var args []any
	if scriptID != "" {
		where = append(where, "script_id = ?")
		args = append(args, scriptID)
	}
	if postID != "" {
		where = append(where, "post_id = ?")
		args = append(args, postID)
	}
	if kind != "" {
		if kind != "voice" && kind != "sfx" && kind != "music" {
			return nil, httpx.Fail(http.StatusBadRequest, "bad_kind", "The kind must be voice, sfx or music.")
		}
		where = append(where, "kind = ?")
		args = append(args, kind)
	}
	q := `SELECT ` + takeColumns + ` FROM takes`
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, " AND ")
	}
	q += ` ORDER BY created_at DESC LIMIT 500`
	rows, err := s.d.Store.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Take{}
	for rows.Next() {
		t, err := scanTake(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *Service) Take(ctx context.Context, id string) (contract.Take, error) {
	t, err := scanTake(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+takeColumns+` FROM takes WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, httpx.Fail(http.StatusNotFound, "not_found", "That take does not exist. It may have been deleted.")
	}
	return t, err
}

func (s *Service) Choose(ctx context.Context, takeID string) error {
	t, err := s.Take(ctx, takeID)
	if err != nil {
		return err
	}
	if t.Status == "failed" || t.Status == "pending" || t.AssetID == "" {
		return httpx.Fail(http.StatusConflict, "not_ready", "This take has no audio, so it cannot be chosen. Make a new take instead.")
	}
	err = s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if t.BeatID != "" {
			_, err = tx.ExecContext(ctx, `UPDATE takes SET status = 'ready' WHERE beat_id = ? AND id <> ? AND status = 'chosen'`, t.BeatID, t.ID)
		} else if t.PostID != "" {
			_, err = tx.ExecContext(ctx, `UPDATE takes SET status = 'ready' WHERE post_id = ? AND kind = ? AND beat_id = '' AND id <> ? AND status = 'chosen'`, t.PostID, t.Kind, t.ID)
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE takes SET status = 'chosen' WHERE id = ?`, t.ID)
		return err
	})
	if err != nil {
		return err
	}
	if t.BeatID != "" && s.svc().Scripts != nil {
		if err := s.svc().Scripts.SetBeatTake(ctx, t.BeatID, t.ID); err != nil {
			return err
		}
	}
	t.Status = "chosen"
	s.publish(t)
	return nil
}

func (s *Service) Reject(ctx context.Context, takeID string) error {
	t, err := s.Take(ctx, takeID)
	if err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE takes SET status = 'rejected' WHERE id = ?`, t.ID); err != nil {
		return err
	}
	if t.BeatID != "" && s.svc().Scripts != nil {
		b, err := s.svc().Scripts.Beat(ctx, t.BeatID)
		if err == nil && b.TakeID == t.ID {
			if err := s.svc().Scripts.SetBeatTake(ctx, t.BeatID, ""); err != nil {
				return err
			}
		}
	}
	t.Status = "rejected"
	s.publish(t)
	return nil
}

func (s *Service) recentRequestID(ctx context.Context, takeID string) string {
	if takeID == "" {
		return ""
	}
	var rid string
	var at int64
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT request_id, created_at FROM takes WHERE id = ? AND kind = 'voice'`, takeID).Scan(&rid, &at)
	if err != nil || store.Now()-at > stitchMaxAgeMS {
		return ""
	}
	return rid
}
