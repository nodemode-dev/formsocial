package script

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Service struct {
	d *app.Deps
}

var _ contract.Scripts = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const scriptColumns = `id, COALESCE(post_id, ''), seq, number, title, length_ms, full_read, voice_id, model_id, status, rev`

const beatColumns = `id, script_id, position, start_ms, end_ms, on_screen, line, take_id`

var statuses = map[string]bool{"proposed": true, "approved": true, "voiced": true, "rendered": true}

func notFound() error {
	return httpx.Fail(http.StatusNotFound, "not_found", "that script does not exist")
}

func scanScript(row interface{ Scan(...any) error }) (contract.Script, error) {
	var s contract.Script
	err := row.Scan(&s.ID, &s.PostID, &s.Seq, &s.Number, &s.Title, &s.LengthMS, &s.FullRead, &s.VoiceID, &s.ModelID, &s.Status, &s.Rev)
	s.Beats = []contract.Beat{}
	return s, err
}

func scanBeat(row interface{ Scan(...any) error }) (contract.Beat, error) {
	var b contract.Beat
	err := row.Scan(&b.ID, &b.ScriptID, &b.Position, &b.StartMS, &b.EndMS, &b.OnScreen, &b.Line, &b.TakeID)
	return b, err
}

func loadScript(ctx context.Context, q queryer, id string) (contract.Script, error) {
	s, err := scanScript(q.QueryRowContext(ctx, `SELECT `+scriptColumns+` FROM scripts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, notFound()
	}
	if err != nil {
		return s, err
	}
	s.Beats, err = loadBeats(ctx, q, id)
	return s, err
}

func loadBeats(ctx context.Context, q queryer, scriptID string) ([]contract.Beat, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+beatColumns+` FROM script_beats WHERE script_id = ? ORDER BY position, start_ms`, scriptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Beat{}
	for rows.Next() {
		b, err := scanBeat(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]contract.Script, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+scriptColumns+` FROM scripts `+where+` ORDER BY seq, title`, args...)
	if err != nil {
		return nil, err
	}
	list := []contract.Script{}
	for rows.Next() {
		sc, err := scanScript(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, sc)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	index := map[string]int{}
	for i, sc := range list {
		index[sc.ID] = i
	}
	brows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+beatColumns+` FROM script_beats ORDER BY script_id, position, start_ms`)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		b, err := scanBeat(brows)
		if err != nil {
			return nil, err
		}
		if i, ok := index[b.ScriptID]; ok {
			list[i].Beats = append(list[i].Beats, b)
		}
	}
	return list, brows.Err()
}

func (s *Service) List(ctx context.Context) ([]contract.Script, error) {
	return s.list(ctx, "")
}

func (s *Service) ForPost(ctx context.Context, postID string) ([]contract.Script, error) {
	return s.list(ctx, `WHERE post_id = ?`, postID)
}

func (s *Service) Get(ctx context.Context, id string) (contract.Script, error) {
	return loadScript(ctx, s.d.Store.Read, id)
}

func (s *Service) Beat(ctx context.Context, id string) (contract.Beat, error) {
	b, err := scanBeat(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+beatColumns+` FROM script_beats WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, httpx.Fail(http.StatusNotFound, "not_found", "that beat does not exist")
	}
	return b, err
}

func (s *Service) SetStatus(ctx context.Context, id, status string) error {
	if !statuses[status] {
		return httpx.Fail(http.StatusBadRequest, "bad_status", "the status must be proposed, approved, voiced or rendered")
	}
	postID, err := s.execOne(ctx, id, `UPDATE scripts SET status = ?, updated_at = ? WHERE id = ?`, status, store.Now(), id)
	if err != nil {
		return err
	}
	s.touch(postID)
	return nil
}

func (s *Service) SetBeatTake(ctx context.Context, beatID, takeID string) error {
	var scriptID, postID string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT b.script_id, COALESCE(s.post_id, '') FROM script_beats b JOIN scripts s ON s.id = b.script_id WHERE b.id = ?`, beatID).Scan(&scriptID, &postID)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.Fail(http.StatusNotFound, "not_found", "that beat does not exist")
		}
		if err != nil {
			return err
		}
		old, err := loadBeats(ctx, tx, scriptID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE script_beats SET take_id = ? WHERE id = ?`, takeID, beatID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE scripts SET updated_at = ? WHERE id = ?`, store.Now(), scriptID); err != nil {
			return err
		}
		return settleAfter(ctx, tx, scriptID, old)
	})
	if err != nil {
		return err
	}
	s.touch(postID)
	return nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	var postID string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(post_id, '') FROM scripts WHERE id = ?`, id).Scan(&postID)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM scripts WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return err
	}
	s.touch(postID)
	return nil
}

func (s *Service) execOne(ctx context.Context, id, query string, args ...any) (string, error) {
	var postID string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(post_id, '') FROM scripts WHERE id = ?`, id).Scan(&postID)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, query, args...)
		return err
	})
	return postID, err
}

func (s *Service) touch(postIDs ...string) {
	if s.d.Services == nil || s.d.Services.Events == nil {
		return
	}
	seen := map[string]bool{}
	for _, id := range postIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		s.d.Services.Events.Publish(contract.TopicPost, map[string]string{"id": id, "post_id": id, "reason": "script"})
	}
}

func joinLines(beats []contract.Beat) string {
	ordered := append([]contract.Beat(nil), beats...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Position < ordered[j].Position })
	parts := []string{}
	for _, b := range ordered {
		if line := strings.TrimSpace(b.Line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}
