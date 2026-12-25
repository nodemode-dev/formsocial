package post

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const variantColumns = `id, post_id, platform, label, body, link, COALESCE(asset_id, ''), status, remote_id, remote_url, published_at, position, rev, updated_at`

var variantStatuses = map[string]bool{"draft": true, "ready": true, "published": true, "failed": true}

func scanVariant(row interface{ Scan(...any) error }) (contract.Variant, error) {
	var v contract.Variant
	err := row.Scan(&v.ID, &v.PostID, &v.Platform, &v.Label, &v.Body, &v.Link, &v.AssetID, &v.Status, &v.RemoteID, &v.RemoteURL, &v.PublishedAt, &v.Position, &v.Rev, &v.UpdatedAt)
	if err == nil {
		v.Count, v.Limit = Measure(v.Platform, v.Body, v.Link)
	}
	return v, err
}

func (s *Service) variants(ctx context.Context, postID string) ([]contract.Variant, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+variantColumns+` FROM post_variants WHERE post_id = ? ORDER BY position, platform, label, id`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Variant{}
	for rows.Next() {
		v, err := scanVariant(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (s *Service) Variant(ctx context.Context, id string) (contract.Variant, error) {
	v, err := scanVariant(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+variantColumns+` FROM post_variants WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return v, errNoVariant
	}
	return v, err
}

func (s *Service) checkVariant(ctx context.Context, tx *sql.Tx, v *contract.Variant) error {
	v.Platform = strings.ToLower(strings.TrimSpace(v.Platform))
	v.Label = strings.TrimSpace(v.Label)
	v.Link = strings.TrimSpace(v.Link)
	v.AssetID = strings.TrimSpace(v.AssetID)
	if _, ok := lookup(v.Platform); !ok {
		return httpx.Fail(http.StatusBadRequest, "unknown_platform", "That platform is not one FormSocial knows. Pick one from the platform list.")
	}
	if v.Status == "" {
		v.Status = "draft"
	}
	if !variantStatuses[v.Status] {
		return httpx.Fail(http.StatusBadRequest, "bad_status", "A platform version can be draft, ready, published or failed.")
	}
	if v.AssetID != "" {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM assets WHERE id = ?`, v.AssetID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return httpx.Fail(http.StatusBadRequest, "unknown_asset", "That media file is not in the library. Pick another one.")
		}
	}
	var clash int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM post_variants WHERE post_id = ? AND platform = ? AND label = ? AND id <> ?`, v.PostID, v.Platform, v.Label, v.ID).Scan(&clash); err != nil {
		return err
	}
	if clash > 0 {
		return httpx.Fail(http.StatusConflict, "label_taken", "This post already has a version for that platform with the same label. Give this one a different label.")
	}
	return nil
}

func ownEdit(ctx context.Context) bool {
	p := contract.PrincipalFrom(ctx)
	return p != nil && p.Role == "owner" && (p.Via == "session" || p.Via == "tab" || p.Via == "recipe")
}

const wasApproved = `(status IN ('approved', 'scheduled') OR (status = 'published' AND EXISTS (SELECT 1 FROM post_variants WHERE post_id = posts.id AND status <> 'published')))`

func reviewAgain(ctx context.Context, tx *sql.Tx, postID string) error {
	if ownEdit(ctx) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE posts SET status = 'in_review' WHERE id = ? AND `+wasApproved, postID)
	return err
}

func (s *Service) ReviewAgain(ctx context.Context, postID string) error {
	if ownEdit(ctx) {
		return nil
	}
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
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

func (s *Service) SaveVariant(ctx context.Context, v contract.Variant) (contract.Variant, error) {
	now := store.Now()
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if v.ID != "" {
			var postID string
			var rev int
			var old contract.Variant
			err := tx.QueryRowContext(ctx, `SELECT post_id, rev, platform, body, link, COALESCE(asset_id, '') FROM post_variants WHERE id = ?`, v.ID).Scan(&postID, &rev, &old.Platform, &old.Body, &old.Link, &old.AssetID)
			if errors.Is(err, sql.ErrNoRows) {
				return errNoVariant
			}
			if err != nil {
				return err
			}
			if v.PostID != "" && v.PostID != postID {
				return errNoVariant
			}
			v.PostID = postID
			if v.Rev != rev {
				return errStale
			}
			if err := s.checkVariant(ctx, tx, &v); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `UPDATE post_variants SET platform = ?, label = ?, body = ?, link = ?, asset_id = ?, status = ?, remote_id = ?, remote_url = ?, published_at = ?, position = ?, rev = rev + 1, updated_at = ? WHERE id = ? AND rev = ?`,
				v.Platform, v.Label, v.Body, v.Link, nullable(v.AssetID), v.Status, v.RemoteID, v.RemoteURL, v.PublishedAt, v.Position, now, v.ID, v.Rev)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errStale
			}
			if old.Platform != v.Platform || old.Body != v.Body || old.Link != v.Link || old.AssetID != v.AssetID {
				if err := reviewAgain(ctx, tx, v.PostID); err != nil {
					return err
				}
			}
			return s.touch(ctx, tx, v.PostID)
		}
		if err := s.postExists(ctx, tx, v.PostID); err != nil {
			return err
		}
		if err := s.checkVariant(ctx, tx, &v); err != nil {
			return err
		}
		if v.Position <= 0 {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM post_variants WHERE post_id = ?`, v.PostID).Scan(&v.Position); err != nil {
				return err
			}
		}
		v.ID = store.NewID()
		_, err := tx.ExecContext(ctx, `INSERT INTO post_variants (id, post_id, platform, label, body, link, asset_id, status, remote_id, remote_url, published_at, position, rev, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
			v.ID, v.PostID, v.Platform, v.Label, v.Body, v.Link, nullable(v.AssetID), v.Status, v.RemoteID, v.RemoteURL, v.PublishedAt, v.Position, now)
		if err != nil {
			return err
		}
		if err := reviewAgain(ctx, tx, v.PostID); err != nil {
			return err
		}
		return s.touch(ctx, tx, v.PostID)
	})
	if err != nil {
		return contract.Variant{}, err
	}
	out, err := s.Variant(ctx, v.ID)
	if err != nil {
		return out, err
	}
	s.publishPost(ctx, out.PostID)
	return out, nil
}

func (s *Service) DeleteVariant(ctx context.Context, id string) error {
	var postID string
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT post_id FROM post_variants WHERE id = ?`, id).Scan(&postID)
		if errors.Is(err, sql.ErrNoRows) {
			return errNoVariant
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM post_variants WHERE id = ?`, id); err != nil {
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

func (s *Service) ReorderVariants(ctx context.Context, postID string, ids []string) ([]contract.Variant, error) {
	err := s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.postExists(ctx, tx, postID); err != nil {
			return err
		}
		have := map[string]bool{}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM post_variants WHERE post_id = ?`, postID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			have[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !have[id] || seen[id] {
				return httpx.Fail(http.StatusConflict, "order_mismatch", "The list of versions changed while you were sorting. Reload the post and sort again.")
			}
			seen[id] = true
		}
		if len(seen) != len(have) {
			return httpx.Fail(http.StatusConflict, "order_mismatch", "The list of versions changed while you were sorting. Reload the post and sort again.")
		}
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE post_variants SET position = ? WHERE id = ?`, i, id); err != nil {
				return err
			}
		}
		return s.touch(ctx, tx, postID)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.variants(ctx, postID)
	if err != nil {
		return nil, err
	}
	s.publishPost(ctx, postID)
	return list, nil
}
