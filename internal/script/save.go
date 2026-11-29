package script

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func stale() error {
	return httpx.Fail(http.StatusConflict, "stale", "this script was changed by someone else. Reload it, then make your change again.")
}

func (s *Service) Save(ctx context.Context, in contract.Script) (contract.Script, error) {
	if err := cleanScript(&in); err != nil {
		return in, err
	}
	var id string
	var touched []string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if in.PostID != "" {
			var have int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE id = ?`, in.PostID).Scan(&have); err != nil {
				return err
			}
			if have == 0 {
				return httpx.Fail(http.StatusBadRequest, "no_post", "the post this script belongs to does not exist")
			}
		}
		now := store.Now()
		var old []contract.Beat
		if in.ID == "" {
			id = store.NewID()
			status := in.Status
			if status == "" {
				status = "proposed"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO scripts (id, post_id, seq, number, title, length_ms, full_read, voice_id, model_id, status, rev, updated_at) VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
				id, in.PostID, in.Seq, in.Number, in.Title, in.LengthMS, in.FullRead, in.VoiceID, in.ModelID, status, now); err != nil {
				return err
			}
		} else {
			id = in.ID
			cur, err := loadScript(ctx, tx, id)
			if err != nil {
				return err
			}
			if cur.Rev != in.Rev {
				return stale()
			}
			old = cur.Beats
			status := in.Status
			if status == "" {
				status = cur.Status
			}
			if _, err := tx.ExecContext(ctx, `UPDATE scripts SET post_id = NULLIF(?, ''), seq = ?, number = ?, title = ?, length_ms = ?, full_read = ?, voice_id = ?, model_id = ?, status = ?, rev = rev + 1, updated_at = ? WHERE id = ?`,
				in.PostID, in.Seq, in.Number, in.Title, in.LengthMS, in.FullRead, in.VoiceID, in.ModelID, status, now, id); err != nil {
				return err
			}
			touched = append(touched, cur.PostID)
		}
		if in.Beats == nil {
			return checkBeats(in.LengthMS, old)
		}
		if err := checkBeats(in.LengthMS, in.Beats); err != nil {
			return err
		}
		if err := replaceBeats(ctx, tx, id, old, in.Beats); err != nil {
			return err
		}
		if in.FullRead == "" || in.FullRead == joinLines(old) {
			if _, err := tx.ExecContext(ctx, `UPDATE scripts SET full_read = ? WHERE id = ?`, joinLines(in.Beats), id); err != nil {
				return err
			}
		}
		if in.ID == "" {
			return nil
		}
		return settleAfter(ctx, tx, id, old)
	})
	if err != nil {
		return in, err
	}
	touched = append(touched, in.PostID)
	s.touch(touched...)
	return s.Get(ctx, id)
}

func replaceBeats(ctx context.Context, tx *sql.Tx, scriptID string, old, beats []contract.Beat) error {
	have := map[string]contract.Beat{}
	for _, b := range old {
		have[b.ID] = b
	}
	keep := map[string]bool{}
	for _, b := range beats {
		if _, ok := have[b.ID]; ok && b.ID != "" {
			keep[b.ID] = true
		}
	}
	for _, b := range old {
		if !keep[b.ID] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM script_beats WHERE id = ?`, b.ID); err != nil {
				return err
			}
		}
	}
	for i, b := range beats {
		if prev, ok := have[b.ID]; ok && b.ID != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE script_beats SET position = ?, start_ms = ?, end_ms = ?, on_screen = ?, line = ? WHERE id = ?`,
				i, b.StartMS, b.EndMS, b.OnScreen, b.Line, prev.ID); err != nil {
				return err
			}
			if takeOutdated(prev, b) {
				if err := unchoose(ctx, tx, prev.ID); err != nil {
					return err
				}
			}
			continue
		}
		id := b.ID
		if id != "" {
			var used int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM script_beats WHERE id = ?`, id).Scan(&used); err != nil {
				return err
			}
			if used > 0 {
				id = ""
			}
		}
		if id == "" {
			id = store.NewID()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO script_beats (id, script_id, position, start_ms, end_ms, on_screen, line, take_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, scriptID, i, b.StartMS, b.EndMS, b.OnScreen, b.Line, b.TakeID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SaveBeat(ctx context.Context, in contract.Beat) (contract.Beat, error) {
	var saved string
	var postID string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		scriptID := in.ScriptID
		if in.ID != "" {
			err := tx.QueryRowContext(ctx, `SELECT script_id FROM script_beats WHERE id = ?`, in.ID).Scan(&scriptID)
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.Fail(http.StatusNotFound, "not_found", "that beat does not exist")
			}
			if err != nil {
				return err
			}
			if in.ScriptID != "" && in.ScriptID != scriptID {
				return httpx.Fail(http.StatusBadRequest, "wrong_script", "that beat belongs to a different script")
			}
		}
		sc, err := loadScript(ctx, tx, scriptID)
		if err != nil {
			return err
		}
		postID = sc.PostID
		beats := append([]contract.Beat(nil), sc.Beats...)
		at := -1
		for i, b := range beats {
			if b.ID == in.ID && in.ID != "" {
				at = i
			}
		}
		outdated := false
		if at >= 0 {
			outdated = takeOutdated(beats[at], in)
			in.TakeID = beats[at].TakeID
			if outdated {
				in.TakeID = ""
			}
			beats[at] = in
		} else {
			if in.Position <= 0 || in.Position > len(beats) {
				in.Position = len(beats)
			}
			beats = append(beats, in)
			copy(beats[in.Position+1:], beats[in.Position:])
			beats[in.Position] = in
		}
		if err := checkBeats(sc.LengthMS, beats); err != nil {
			return err
		}
		prev := joinLines(sc.Beats)
		if at >= 0 {
			saved = in.ID
			if _, err := tx.ExecContext(ctx, `UPDATE script_beats SET start_ms = ?, end_ms = ?, on_screen = ?, line = ? WHERE id = ?`, in.StartMS, in.EndMS, in.OnScreen, in.Line, in.ID); err != nil {
				return err
			}
			if outdated {
				if err := unchoose(ctx, tx, in.ID); err != nil {
					return err
				}
			}
		} else {
			saved = store.NewID()
			if _, err := tx.ExecContext(ctx, `UPDATE script_beats SET position = position + 1 WHERE script_id = ? AND position >= ?`, scriptID, in.Position); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO script_beats (id, script_id, position, start_ms, end_ms, on_screen, line, take_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				saved, scriptID, in.Position, in.StartMS, in.EndMS, in.OnScreen, in.Line, in.TakeID); err != nil {
				return err
			}
		}
		for i := range beats {
			beats[i].Position = i
		}
		fullRead := sc.FullRead
		if fullRead == "" || fullRead == prev {
			fullRead = joinLines(beats)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE scripts SET full_read = ?, updated_at = ? WHERE id = ?`, fullRead, store.Now(), scriptID); err != nil {
			return err
		}
		return settleAfter(ctx, tx, scriptID, sc.Beats)
	})
	if err != nil {
		return in, err
	}
	s.touch(postID)
	return s.Beat(ctx, saved)
}
