package render

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type payload struct {
	RenderID      string       `json:"render_id"`
	PostID        string       `json:"post_id"`
	SourceAssetID string       `json:"source_asset_id"`
	Mix           contract.Mix `json:"mix"`
	Print         string       `json:"print,omitempty"`
}

type result struct {
	Render   contract.Render `json:"render"`
	GainDB   float64         `json:"gain_db"`
	Loudness loudness        `json:"loudness"`
	Command  string          `json:"command"`
}

const renderColumns = `id, post_id, mix_id, source_asset_id, output_asset_id, status, error, job_id, created_at, finished_at`

func scanRender(row interface{ Scan(...any) error }) (contract.Render, error) {
	var r contract.Render
	var mix, out sql.NullString
	err := row.Scan(&r.ID, &r.PostID, &mix, &r.SourceAssetID, &out, &r.Status, &r.Error, &r.JobID, &r.CreatedAt, &r.FinishedAt)
	r.MixID, r.OutputAssetID = mix.String, out.String
	return r, err
}

func (s *Service) getRender(ctx context.Context, id string) (contract.Render, error) {
	r, err := scanRender(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+renderColumns+` FROM renders WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, httpx.Fail(http.StatusNotFound, "not_found", "That render does not exist.")
	}
	return r, err
}

func (s *Service) command(ctx context.Context, id string) string {
	var c string
	_ = s.d.Store.Read.QueryRowContext(ctx, `SELECT command FROM renders WHERE id = ?`, id).Scan(&c)
	return c
}

func (s *Service) Renders(ctx context.Context, postID string) ([]contract.Render, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+renderColumns+` FROM renders WHERE post_id = ? ORDER BY created_at`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Render{}
	for rows.Next() {
		r, err := scanRender(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func clips(p contract.Post) []contract.Asset {
	var out []contract.Asset
	for _, a := range p.Assets {
		if a.Kind == "video" && (a.Role == "" || a.Role == "clip") {
			out = append(out, a)
		}
	}
	return out
}

func (s *Service) RenderPost(ctx context.Context, postID string) ([]contract.Job, error) {
	p, err := s.d.Services.Posts.Get(ctx, postID)
	if err != nil {
		return nil, err
	}
	list := clips(p)
	if len(list) == 0 {
		return nil, httpx.Fail(http.StatusConflict, "no_clips", "This post has no video clips to put the audio into. Attach a clip first.")
	}
	jobs := []contract.Job{}
	for _, a := range list {
		j, err := s.RenderAsset(ctx, postID, a.ID)
		if err != nil {
			return jobs, err
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

func (s *Service) RenderAsset(ctx context.Context, postID, sourceAssetID string) (contract.Job, error) {
	if _, _, err := s.Tooling(ctx); err != nil {
		return contract.Job{}, err
	}
	p, err := s.d.Services.Posts.Get(ctx, postID)
	if err != nil {
		return contract.Job{}, err
	}
	found := false
	for _, a := range clips(p) {
		found = found || a.ID == sourceAssetID
	}
	if !found {
		return contract.Job{}, httpx.Fail(http.StatusNotFound, "not_a_clip", "That video is not attached to this post as a clip.")
	}
	m, err := s.Mix(ctx, postID)
	if err != nil {
		return contract.Job{}, err
	}
	if len(m.Layers) == 0 {
		return contract.Job{}, httpx.Fail(http.StatusConflict, "nothing_to_mix", "This post has no chosen voice, music or sound effect takes yet. Choose a take first.")
	}
	var mixID any
	if m.ID != "" {
		mixID = m.ID
	}
	var id, status string
	err = s.d.Store.Read.QueryRowContext(ctx, `SELECT id, status FROM renders WHERE post_id = ? AND source_asset_id = ?`, postID, sourceAssetID).Scan(&id, &status)
	now := store.Now()
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id = store.NewID()
		_, err = s.d.Store.Write.ExecContext(ctx, `INSERT INTO renders (id, post_id, mix_id, source_asset_id, status, created_at) VALUES (?, ?, ?, ?, 'pending', ?)`, id, postID, mixID, sourceAssetID, now)
	case err != nil:
	case status == "pending" || status == "running":
		return contract.Job{}, httpx.Fail(http.StatusConflict, "busy", "This clip is already being rendered. Wait for it to finish.")
	default:
		_, err = s.d.Store.Write.ExecContext(ctx, `UPDATE renders SET mix_id = ?, status = 'pending', error = '', command = '', created_at = ?, finished_at = 0 WHERE id = ?`, mixID, now, id)
	}
	if err != nil {
		return contract.Job{}, err
	}
	j, err := s.d.Services.Jobs.Enqueue(ctx, jobKind, payload{RenderID: id, PostID: postID, SourceAssetID: sourceAssetID, Mix: m, Print: s.print(ctx, m, sourceAssetID)})
	if err != nil {
		_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE renders SET status = 'failed', error = ?, finished_at = ? WHERE id = ?`, "The render could not be queued.", store.Now(), id)
		return contract.Job{}, err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE renders SET job_id = ? WHERE id = ?`, j.ID, id); err != nil {
		return j, err
	}
	s.tell(id)
	return j, nil
}

func (s *Service) Recover(ctx context.Context) error {
	_, err := s.d.Store.Write.ExecContext(ctx, `UPDATE renders SET status = 'failed', error = 'The server stopped while this clip was rendering.', finished_at = ? WHERE status IN ('pending','running')`, store.Now())
	return err
}

func (s *Service) dropped(job contract.Job) {
	var p payload
	if json.Unmarshal([]byte(job.Payload), &p) == nil {
		s.mark(p.RenderID, "failed", "The render was cancelled.", "")
	}
}

func (s *Service) tell(id string) {
	if r, err := s.getRender(context.Background(), id); err == nil {
		s.d.Services.Events.Publish(contract.TopicRender, r)
	}
}

func (s *Service) mark(id, status, msg, output string) {
	bg := context.Background()
	if status == "running" {
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE renders SET status = 'running', error = '' WHERE id = ?`, id)
	} else {
		var out any
		if output != "" {
			out = output
		}
		_, _ = s.d.Store.Write.ExecContext(bg, `UPDATE renders SET status = ?, error = ?, output_asset_id = COALESCE(?, output_asset_id), finished_at = ? WHERE id = ?`, status, msg, out, store.Now(), id)
	}
	s.tell(id)
}

func (s *Service) renderDir(id string) string {
	return filepath.Join(s.d.Config.RenderDir(), id[:2], id)
}

func stem(name string) string {
	base := filepath.Base(name)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (s *Service) afterReady(ctx context.Context, postID, scriptID string) {
	if scriptID == "" {
		return
	}
	var total, ready int
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(status = 'ready'), 0) FROM renders WHERE post_id = ?`, postID).Scan(&total, &ready); err != nil {
		return
	}
	if total > 0 && total == ready {
		if err := s.d.Services.Scripts.SetStatus(ctx, scriptID, "rendered"); err != nil {
			s.d.Log.Warn("could not mark the script rendered", "script", scriptID, "err", err)
		}
	}
}
