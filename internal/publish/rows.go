package publish

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const pubColumns = `id, post_id, variant_id, account_id, platform, asset_id, state, remote_id, remote_url, note, error, dry_run, handoff, job_id, run_id, created_by, created_at, finished_at`

func scanPub(row interface{ Scan(...any) error }) (contract.Publication, error) {
	var p contract.Publication
	var dry int
	var handoff string
	err := row.Scan(&p.ID, &p.PostID, &p.VariantID, &p.AccountID, &p.Platform, &p.AssetID, &p.State, &p.RemoteID, &p.RemoteURL, &p.Note, &p.Error, &dry, &handoff, &p.JobID, &p.RunID, &p.CreatedBy, &p.CreatedAt, &p.FinishedAt)
	if err != nil {
		return p, err
	}
	p.DryRun = dry == 1
	if handoff != "" {
		var h contract.Handoff
		if json.Unmarshal([]byte(handoff), &h) == nil {
			p.Handoff = &h
		}
	}
	return p, nil
}

func (s *Service) Publication(ctx context.Context, id string) (contract.Publication, error) {
	p, err := scanPub(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+pubColumns+` FROM publications WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, httpx.Fail(http.StatusNotFound, "not_found", "There is no such publication. It may have been removed with its post.")
	}
	return p, err
}

func (s *Service) Publications(ctx context.Context, postID string) ([]contract.Publication, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+pubColumns+` FROM publications WHERE post_id = ? ORDER BY created_at DESC, id DESC`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Publication{}
	for rows.Next() {
		p, err := scanPub(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *Service) insertPub(ctx context.Context, p contract.Publication) error {
	dry := 0
	if p.DryRun {
		dry = 1
	}
	_, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO publications (id, post_id, variant_id, account_id, platform, asset_id, state, dry_run, run_id, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, 'queued', ?, ?, ?, ?)`,
		p.ID, p.PostID, p.VariantID, p.AccountID, p.Platform, p.AssetID, dry, p.RunID, p.CreatedBy, p.CreatedAt)
	return err
}

func (s *Service) Recover(ctx context.Context) error {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT DISTINCT platform FROM publications WHERE state IN ('queued','running')`)
	if err != nil {
		return err
	}
	var platforms []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		platforms = append(platforms, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range platforms {
		why := "The server stopped while this post was going out. Check " + s.platformName(p) + " before publishing again, in case it went out."
		if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE publications SET state = 'failed', error = ?, finished_at = ? WHERE platform = ? AND state IN ('queued','running')`, why, store.Now(), p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) dropped(job contract.Job) {
	var in payload
	if json.Unmarshal([]byte(job.Payload), &in) != nil {
		return
	}
	pub, err := s.Publication(context.Background(), in.PublicationID)
	if err != nil || pub.State != "queued" {
		return
	}
	pub.State, pub.Error = contract.PublicationFailed, "It was cancelled before it was posted."
	if _, err := s.settle(context.Background(), pub); err != nil {
		s.d.Log.Warn("could not close a cancelled publication", "publication", pub.ID, "err", err)
	}
}

func (s *Service) setJob(ctx context.Context, id, jobID string) error {
	_, err := s.d.Store.Write.ExecContext(ctx, `UPDATE publications SET job_id = ? WHERE id = ?`, jobID, id)
	return err
}

func (s *Service) markRunning(ctx context.Context, id, jobID string) error {
	_, err := s.d.Store.Write.ExecContext(ctx, `UPDATE publications SET state = 'running', job_id = ? WHERE id = ? AND state IN ('queued','running')`, jobID, id)
	return err
}

func (s *Service) finishPub(ctx context.Context, p contract.Publication) (contract.Publication, error) {
	handoff := ""
	if p.Handoff != nil {
		raw, err := json.Marshal(p.Handoff)
		if err != nil {
			return p, err
		}
		handoff = string(raw)
	}
	_, err := s.d.Store.Write.ExecContext(ctx, `UPDATE publications SET state = ?, account_id = ?, asset_id = ?, remote_id = ?, remote_url = ?, note = ?, error = ?, handoff = ?, finished_at = ? WHERE id = ?`,
		p.State, p.AccountID, p.AssetID, p.RemoteID, p.RemoteURL, p.Note, p.Error, handoff, store.Now(), p.ID)
	if err != nil {
		return p, err
	}
	return s.Publication(ctx, p.ID)
}

func (s *Service) busy(ctx context.Context, variantID string) (string, error) {
	var state string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT state FROM publications WHERE variant_id = ? AND state IN ('queued','running','pending') AND dry_run = 0 LIMIT 1`, variantID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return state, err
}

func (s *Service) busyError(platform, state string) error {
	name := s.platformName(platform)
	if state == contract.PublicationPending {
		return httpx.Fail(http.StatusConflict, "busy", fmt.Sprintf("%s is still working on this text. Press Check on its entry in Publish.", name))
	}
	return httpx.Fail(http.StatusConflict, "busy", fmt.Sprintf("This %s text is already being published. Wait for it to finish.", name))
}

func (s *Service) addNote(ctx context.Context, id, note string) {
	_, _ = s.d.Store.Write.ExecContext(context.WithoutCancel(ctx), `UPDATE publications SET note = CASE WHEN note = '' THEN ? ELSE note || ' ' || ? END WHERE id = ?`, note, note, id)
}

func (s *Service) postOfVariant(ctx context.Context, variantID string) (string, error) {
	var postID string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT post_id FROM post_variants WHERE id = ?`, variantID).Scan(&postID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.Fail(http.StatusNotFound, "not_found", "There is no such platform text. It may have been deleted; reload the post.")
	}
	return postID, err
}
