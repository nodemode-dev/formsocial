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

const (
	defaultLimit = 50
	maxLimit     = 200
	postColumns  = `id, COALESCE(app_id, ''), series, title, caption, status, publish_at, rev, COALESCE(created_by, ''), created_at, updated_at`
)

func scanPost(row interface{ Scan(...any) error }) (contract.Post, error) {
	var p contract.Post
	err := row.Scan(&p.ID, &p.AppID, &p.Series, &p.Title, &p.Caption, &p.Status, &p.PublishAt, &p.Rev, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *Service) List(ctx context.Context, f contract.PostFilter) ([]contract.Post, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.Status != "" {
		if !validStatus(f.Status) {
			return nil, httpx.Fail(http.StatusBadRequest, "bad_status", "That status is not one FormSocial knows. Use draft, in_review, approved, scheduled, published or archived.")
		}
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.AppID != "" {
		where = append(where, "app_id = ?")
		args = append(args, f.AppID)
	}
	if f.Series != "" {
		where = append(where, "series = ?")
		args = append(args, f.Series)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + likeEscape(q) + "%"
		where = append(where, `(title LIKE ? ESCAPE '\' OR caption LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	if f.After != "" {
		var at int64
		err := s.d.Store.Read.QueryRowContext(ctx, `SELECT updated_at FROM posts WHERE id = ?`, f.After).Scan(&at)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, httpx.Fail(http.StatusBadRequest, "bad_cursor", "The list moved on since this page was loaded. Reload the list from the top.")
		}
		if err != nil {
			return nil, err
		}
		where = append(where, "(updated_at < ? OR (updated_at = ? AND id < ?))")
		args = append(args, at, at, f.After)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	args = append(args, limit)
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+postColumns+` FROM posts WHERE `+strings.Join(where, " AND ")+` ORDER BY updated_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Post{}
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *Service) publishPost(ctx context.Context, id string) {
	p, err := s.Get(context.WithoutCancel(ctx), id)
	if err != nil {
		return
	}
	s.publish(p)
}

func (s *Service) Get(ctx context.Context, id string) (contract.Post, error) {
	p, err := scanPost(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+postColumns+` FROM posts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, errNoPost
	}
	if err != nil {
		return p, err
	}
	if p.Variants, err = s.variants(ctx, id); err != nil {
		return p, err
	}
	if p.Assets, err = s.assets(ctx, id); err != nil {
		return p, err
	}
	return p, nil
}

func (s *Service) Create(ctx context.Context, p contract.Post) (contract.Post, error) {
	p.Title = strings.TrimSpace(p.Title)
	p.AppID = strings.TrimSpace(p.AppID)
	if p.Title == "" {
		return contract.Post{}, httpx.Fail(http.StatusBadRequest, "title_needed", "Give the post a title.")
	}
	if err := s.appExists(ctx, p.AppID); err != nil {
		return contract.Post{}, err
	}
	creator := by(ctx)
	id, now := store.NewID(), store.Now()
	_, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO posts (id, app_id, series, title, caption, status, publish_at, rev, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'draft', ?, 1, ?, ?, ?)`,
		id, nullable(p.AppID), strings.TrimSpace(p.Series), p.Title, p.Caption, p.PublishAt, nullable(creator), now, now)
	if err != nil {
		return contract.Post{}, err
	}
	out, err := s.Get(ctx, id)
	if err != nil {
		return out, err
	}
	s.publish(out)
	return out, nil
}

func (s *Service) Update(ctx context.Context, id string, patch contract.PostPatch) (contract.Post, error) {
	cur, err := scanPost(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+postColumns+` FROM posts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return cur, errNoPost
	}
	if err != nil {
		return cur, err
	}
	if patch.Rev != cur.Rev {
		return cur, errStale
	}
	next := cur
	if patch.AppID != nil {
		next.AppID = strings.TrimSpace(*patch.AppID)
		if err := s.appExists(ctx, next.AppID); err != nil {
			return cur, err
		}
	}
	if patch.Series != nil {
		next.Series = strings.TrimSpace(*patch.Series)
	}
	if patch.Title != nil {
		next.Title = strings.TrimSpace(*patch.Title)
		if next.Title == "" {
			return cur, httpx.Fail(http.StatusBadRequest, "title_needed", "A post needs a title. Type one in before you save.")
		}
	}
	if patch.Caption != nil {
		next.Caption = *patch.Caption
	}
	if patch.PublishAt != nil {
		next.PublishAt = *patch.PublishAt
		if next.Status == "scheduled" && next.PublishAt <= store.Now() {
			return cur, httpx.Fail(http.StatusConflict, "not_future", "This post is scheduled, so its publish time must stay in the future. Pick a later time, or unschedule it first.")
		}
	}
	sendBack := !ownEdit(ctx) && (next.Title != cur.Title || next.Caption != cur.Caption)
	res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE posts SET app_id = ?, series = ?, title = ?, caption = ?, publish_at = ?, status = CASE WHEN ? AND status IN ('approved', 'scheduled') THEN 'in_review' ELSE status END, rev = rev + 1, updated_at = ? WHERE id = ? AND rev = ?`,
		nullable(next.AppID), next.Series, next.Title, next.Caption, next.PublishAt, sendBack, store.Now(), id, patch.Rev)
	if err != nil {
		return cur, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return cur, errStale
	}
	out, err := s.Get(ctx, id)
	if err != nil {
		return out, err
	}
	s.publish(out)
	return out, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNoPost
	}
	s.publish(map[string]any{"id": id, "deleted": true})
	return nil
}
