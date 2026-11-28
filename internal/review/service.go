package review

import (
	"context"
	"database/sql"
	"errors"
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

var _ contract.Reviews = (*Service)(nil)

func New(d *app.Deps) (*Service, error) { return &Service{d: d}, nil }

const reviewCols = `id, post_id, COALESCE(requested_by, ''), COALESCE(reviewer_id, ''), state, note, created_at, decided_at`

func scanReview(row interface{ Scan(...any) error }) (contract.Review, error) {
	var r contract.Review
	err := row.Scan(&r.ID, &r.PostID, &r.RequestedBy, &r.ReviewerID, &r.State, &r.Note, &r.CreatedAt, &r.DecidedAt)
	return r, err
}

func (s *Service) review(ctx context.Context, id string) (contract.Review, error) {
	r, err := scanReview(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+reviewCols+` FROM reviews WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, httpx.Fail(http.StatusNotFound, "not_found", "no such review")
	}
	return r, err
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]contract.Review, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+reviewCols+` FROM reviews `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Review{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) tell(kind, postID string, data any) {
	s.d.Services.Events.Publish(contract.TopicReview, map[string]any{"kind": kind, "post_id": postID, "item": data})
}

func (s *Service) userExists(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

func (s *Service) Request(ctx context.Context, postID, reviewerID, note string) (contract.Review, error) {
	p := contract.PrincipalFrom(ctx)
	if p == nil {
		return contract.Review{}, httpx.Fail(http.StatusUnauthorized, "signed_out", "sign in first")
	}
	if strings.TrimSpace(reviewerID) == "" {
		return contract.Review{}, httpx.Fail(http.StatusBadRequest, "no_reviewer", "choose who should review this post")
	}
	ok, err := s.userExists(ctx, reviewerID)
	if err != nil {
		return contract.Review{}, err
	}
	if !ok {
		return contract.Review{}, httpx.Fail(http.StatusBadRequest, "no_such_user", "that reviewer does not exist")
	}
	post, err := s.d.Services.Posts.Get(ctx, postID)
	if err != nil {
		return contract.Review{}, err
	}
	if post.Status != "draft" && post.Status != "in_review" {
		return contract.Review{}, httpx.Fail(http.StatusConflict, "wrong_status", "only a draft can be sent for review; this post is "+post.Status)
	}
	var open int
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews WHERE post_id = ? AND reviewer_id = ? AND state = 'open'`, postID, reviewerID).Scan(&open); err != nil {
		return contract.Review{}, err
	}
	if open > 0 {
		return contract.Review{}, httpx.Fail(http.StatusConflict, "already_open", "this person already has an open review of this post")
	}
	r := contract.Review{ID: store.NewID(), PostID: postID, RequestedBy: p.UserID, ReviewerID: reviewerID, State: "open", Note: strings.TrimSpace(note), CreatedAt: store.Now()}
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO reviews (id, post_id, requested_by, reviewer_id, state, note, created_at, decided_at) VALUES (?, ?, ?, ?, 'open', ?, ?, 0)`,
		r.ID, r.PostID, r.RequestedBy, r.ReviewerID, r.Note, r.CreatedAt); err != nil {
		return r, err
	}
	if post.Status == "draft" {
		if _, err := s.d.Services.Posts.SetStatus(ctx, postID, "in_review"); err != nil {
			_, _ = s.d.Store.Write.ExecContext(ctx, `DELETE FROM reviews WHERE id = ?`, r.ID)
			return contract.Review{}, err
		}
	}
	s.tell("review", postID, r)
	if h := s.d.Services.Hooks; h != nil {
		h.Emit(ctx, contract.EventReviewRequested, r)
	}
	if rc := s.d.Services.Recipes; rc != nil {
		rc.Fire(ctx, contract.TriggerReviewRequested, postID, map[string]string{"review_id": r.ID, "reviewer_id": r.ReviewerID, "note": r.Note})
	}
	return r, nil
}

func (s *Service) Decide(ctx context.Context, reviewID, state, note string) (contract.Review, error) {
	p := contract.PrincipalFrom(ctx)
	if p == nil {
		return contract.Review{}, httpx.Fail(http.StatusUnauthorized, "signed_out", "sign in first")
	}
	if state != "approved" && state != "changes_requested" && state != "withdrawn" {
		return contract.Review{}, httpx.Fail(http.StatusBadRequest, "bad_state", "the answer must be approved, changes_requested or withdrawn")
	}
	r, err := s.review(ctx, reviewID)
	if err != nil {
		return r, err
	}
	if r.State != "open" {
		return r, httpx.Fail(http.StatusConflict, "already_decided", "this review is already closed")
	}
	isReviewer := p.UserID == r.ReviewerID
	isOwner := p.Role == "owner"
	isRequester := p.UserID == r.RequestedBy
	allowed := isReviewer || isOwner || (state == "withdrawn" && isRequester)
	if !allowed {
		return r, httpx.Fail(http.StatusForbidden, "not_your_review", "only the named reviewer or an owner can answer this review")
	}
	r.State, r.DecidedAt = state, store.Now()
	if n := strings.TrimSpace(note); n != "" {
		r.Note = n
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE reviews SET state = ?, note = ?, decided_at = ? WHERE id = ?`, r.State, r.Note, r.DecidedAt, r.ID); err != nil {
		return r, err
	}
	if err := s.moveAfter(ctx, r); err != nil {
		return r, err
	}
	s.tell("review", r.PostID, r)
	if h := s.d.Services.Hooks; h != nil {
		h.Emit(ctx, contract.EventReviewDecided, r)
	}
	return r, nil
}

func (s *Service) moveAfter(ctx context.Context, r contract.Review) error {
	post, err := s.d.Services.Posts.Get(ctx, r.PostID)
	if err != nil {
		return err
	}
	if post.Status != "in_review" {
		return nil
	}
	var open int
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews WHERE post_id = ? AND state = 'open'`, r.PostID).Scan(&open); err != nil {
		return err
	}
	to := ""
	switch r.State {
	case "approved":
		if open == 0 {
			to = "approved"
		}
	case "changes_requested":
		to = "draft"
	case "withdrawn":
		if open == 0 {
			to = "draft"
		}
	}
	if to == "" {
		return nil
	}
	_, err = s.d.Services.Posts.SetStatus(ctx, r.PostID, to)
	return err
}

func (s *Service) ForPost(ctx context.Context, postID string) ([]contract.Review, error) {
	return s.list(ctx, `WHERE post_id = ? ORDER BY created_at, id`, postID)
}

func (s *Service) Queue(ctx context.Context, reviewerID string) ([]contract.Review, error) {
	if reviewerID == "" {
		return s.list(ctx, `WHERE state = 'open' ORDER BY created_at, id`)
	}
	return s.list(ctx, `WHERE state = 'open' AND reviewer_id = ? ORDER BY created_at, id`, reviewerID)
}
