package post

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

var roles = map[string]bool{"clip": true, "still": true, "cover": true}

func (s *Service) assets(ctx context.Context, postID string) ([]contract.Asset, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT a.id, a.kind, a.name, a.mime, a.bytes, a.sha256, a.width, a.height, a.aspect, a.duration_ms, a.fps, a.vcodec, a.acodec, a.has_audio, a.source, a.created_at, pa.role
		FROM post_assets pa JOIN assets a ON a.id = pa.asset_id WHERE pa.post_id = ? ORDER BY pa.position, a.name, a.id`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Asset{}
	for rows.Next() {
		var a contract.Asset
		var audio int
		if err := rows.Scan(&a.ID, &a.Kind, &a.Name, &a.Mime, &a.Bytes, &a.SHA256, &a.Width, &a.Height, &a.Aspect, &a.DurationMS, &a.FPS, &a.VCodec, &a.ACodec, &audio, &a.Source, &a.CreatedAt, &a.Role); err != nil {
			return nil, err
		}
		a.HasAudio = audio != 0
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) AttachAsset(ctx context.Context, postID, assetID, role string, position int) error {
	if role == "" {
		role = "clip"
	}
	if !roles[role] {
		return httpx.Fail(http.StatusBadRequest, "bad_role", "A media file on a post is a clip, a still or a cover.")
	}
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.postExists(ctx, tx, postID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM assets WHERE id = ?`, assetID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return httpx.Fail(http.StatusNotFound, "unknown_asset", "That media file is not in the library. It may have been deleted.")
		}
		var oldRole string
		var oldPosition int
		switch err := tx.QueryRowContext(ctx, `SELECT role, position FROM post_assets WHERE post_id = ? AND asset_id = ?`, postID, assetID).Scan(&oldRole, &oldPosition); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case oldRole == role && (position < 0 || position == oldPosition):
			return nil
		}
		if position < 0 {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM post_assets WHERE post_id = ?`, postID).Scan(&position); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO post_assets (post_id, asset_id, role, position) VALUES (?, ?, ?, ?)
			ON CONFLICT(post_id, asset_id) DO UPDATE SET role = excluded.role, position = excluded.position`, postID, assetID, role, position); err != nil {
			return err
		}
		if err := reviewAgain(ctx, tx, postID); err != nil {
			return err
		}
		return s.touch(ctx, tx, postID)
	})
	if err != nil {
		return err
	}
	s.publishPost(ctx, postID)
	return nil
}

func (s *Service) DetachAsset(ctx context.Context, postID, assetID string) error {
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM post_assets WHERE post_id = ? AND asset_id = ?`, postID, assetID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.Fail(http.StatusNotFound, "not_attached", "That media file is not on this post.")
		}
		if err := reviewAgain(ctx, tx, postID); err != nil {
			return err
		}
		return s.touch(ctx, tx, postID)
	})
	if err != nil {
		return err
	}
	s.publishPost(ctx, postID)
	return nil
}
