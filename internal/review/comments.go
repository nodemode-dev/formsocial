package review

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

const commentCols = `id, post_id, target_kind, target_id, parent_id, COALESCE(author_id, ''), body, resolved, created_at`

func scanComment(row interface{ Scan(...any) error }) (contract.Comment, error) {
	var c contract.Comment
	var resolved int
	err := row.Scan(&c.ID, &c.PostID, &c.TargetKind, &c.TargetID, &c.ParentID, &c.AuthorID, &c.Body, &resolved, &c.CreatedAt)
	c.Resolved = resolved != 0
	return c, err
}

func (s *Service) comment(ctx context.Context, id string) (contract.Comment, error) {
	c, err := scanComment(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+commentCols+` FROM comments WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, httpx.Fail(http.StatusNotFound, "not_found", "no such comment")
	}
	return c, err
}

func (s *Service) Comment(ctx context.Context, c contract.Comment) (contract.Comment, error) {
	p := contract.PrincipalFrom(ctx)
	if p == nil {
		return c, httpx.Fail(http.StatusUnauthorized, "signed_out", "sign in first")
	}
	c.Body = strings.TrimSpace(c.Body)
	if c.Body == "" {
		return c, httpx.Fail(http.StatusBadRequest, "empty_comment", "write something in the comment first")
	}
	if c.TargetKind == "" {
		c.TargetKind = "post"
	}
	switch c.TargetKind {
	case "post", "variant", "beat", "take", "render":
	default:
		return c, httpx.Fail(http.StatusBadRequest, "bad_target", "a comment can be on a post, variant, beat, take or render")
	}
	if _, err := s.d.Services.Posts.Get(ctx, c.PostID); err != nil {
		return c, err
	}
	if c.ParentID != "" {
		parent, err := s.comment(ctx, c.ParentID)
		if err != nil {
			return c, err
		}
		if parent.PostID != c.PostID {
			return c, httpx.Fail(http.StatusBadRequest, "bad_parent", "the comment you reply to belongs to another post")
		}
	}
	c.ID, c.AuthorID, c.Resolved, c.CreatedAt = store.NewID(), p.UserID, false, store.Now()
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO comments (id, post_id, target_kind, target_id, parent_id, author_id, body, resolved, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		c.ID, c.PostID, c.TargetKind, c.TargetID, c.ParentID, c.AuthorID, c.Body, c.CreatedAt); err != nil {
		return c, err
	}
	s.tell("comment", c.PostID, c)
	return c, nil
}

func (s *Service) Comments(ctx context.Context, postID string) ([]contract.Comment, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+commentCols+` FROM comments WHERE post_id = ? ORDER BY created_at, id`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) Resolve(ctx context.Context, commentID string, resolved bool) error {
	c, err := s.comment(ctx, commentID)
	if err != nil {
		return err
	}
	v := 0
	if resolved {
		v = 1
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE comments SET resolved = ? WHERE id = ?`, v, commentID); err != nil {
		return err
	}
	c.Resolved = resolved
	s.tell("comment", c.PostID, c)
	return nil
}
