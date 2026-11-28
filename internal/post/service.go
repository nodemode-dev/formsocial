package post

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Service struct {
	d *app.Deps
}

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

func (s *Service) publish(data any) {
	if s.d.Services != nil && s.d.Services.Events != nil {
		s.d.Services.Events.Publish(contract.TopicPost, data)
	}
}

func (s *Service) touch(ctx context.Context, tx *sql.Tx, postID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE posts SET updated_at = ? WHERE id = ?`, store.Now(), postID)
	return err
}

func (s *Service) postExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return errNoPost
	}
	return nil
}

var (
	errNoPost    = httpx.Fail(http.StatusNotFound, "not_found", "That post does not exist. It may have been deleted.")
	errNoVariant = httpx.Fail(http.StatusNotFound, "not_found", "That platform version does not exist. It may have been deleted.")
	errStale     = httpx.Fail(http.StatusConflict, "stale", "Someone changed this since you opened it. Reload to see the latest version, then make your change again.")
)

func nullable(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func by(ctx context.Context) string {
	if p := contract.PrincipalFrom(ctx); p != nil {
		return p.UserID
	}
	return ""
}
