package post

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

var nextStates = map[string][]string{
	"draft":     {"in_review", "archived"},
	"in_review": {"approved", "draft", "archived"},
	"approved":  {"scheduled", "draft", "archived"},
	"scheduled": {"published", "approved", "archived"},
	"published": {"archived"},
	"archived":  {"draft"},
}

var statusWords = map[string]string{
	"draft":     "draft",
	"in_review": "in review",
	"approved":  "approved",
	"scheduled": "scheduled",
	"published": "published",
	"archived":  "archived",
}

func validStatus(s string) bool {
	_, ok := nextStates[s]
	return ok
}

func allowed(from, to string) bool {
	for _, s := range nextStates[from] {
		if s == to {
			return true
		}
	}
	return false
}

func wordList(states []string) string {
	words := make([]string, len(states))
	for i, s := range states {
		words[i] = statusWords[s]
	}
	switch len(words) {
	case 0:
		return "nothing"
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

func (s *Service) mayReview(ctx context.Context) error {
	p := contract.PrincipalFrom(ctx)
	if p == nil || p.Role == "owner" {
		return nil
	}
	if st := s.d.Services.Settings; st != nil {
		if v, err := st.Get(ctx, "publish.members"); err == nil && strings.EqualFold(strings.TrimSpace(v), "on") {
			return nil
		}
	}
	return httpx.Fail(http.StatusForbidden, "owner_only", "Only an owner can approve or schedule a post. Ask an owner to do this, or to turn on publishing for members in the settings.")
}

func (s *Service) SetStatus(ctx context.Context, id, status string) (contract.Post, error) {
	return s.setStatus(ctx, id, status, nil)
}

func (s *Service) setStatus(ctx context.Context, id, status string, want *int) (contract.Post, error) {
	if !validStatus(status) {
		return contract.Post{}, httpx.Fail(http.StatusBadRequest, "bad_status", "That status is not one FormSocial knows. Use draft, in_review, approved, scheduled, published or archived.")
	}
	var cur string
	var publishAt int64
	var rev int
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT status, publish_at, rev FROM posts WHERE id = ?`, id).Scan(&cur, &publishAt, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return contract.Post{}, errNoPost
	}
	if err != nil {
		return contract.Post{}, err
	}
	if want != nil && *want != rev {
		return contract.Post{}, errStale
	}
	if cur == status {
		return contract.Post{}, httpx.Fail(http.StatusConflict, "same_status", fmt.Sprintf("This post is already %s. From here it can move to %s.", statusWords[cur], wordList(nextStates[cur])))
	}
	if !allowed(cur, status) {
		return contract.Post{}, httpx.Fail(http.StatusConflict, "bad_move", fmt.Sprintf("A post that is %s cannot become %s. From %s it can move to %s.", statusWords[cur], statusWords[status], statusWords[cur], wordList(nextStates[cur])))
	}
	if (cur == "in_review" && status == "approved") || status == "scheduled" {
		if err := s.mayReview(ctx); err != nil {
			return contract.Post{}, err
		}
	}
	now := store.Now()
	if status == "scheduled" && publishAt <= now {
		return contract.Post{}, httpx.Fail(http.StatusConflict, "not_future", "Set a publish time in the future before you schedule this post.")
	}
	res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE posts SET status = ?, rev = rev + 1, updated_at = ? WHERE id = ? AND status = ? AND rev = ?`, status, now, id, cur, rev)
	if err != nil {
		return contract.Post{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.Post{}, errStale
	}
	out, err := s.Get(ctx, id)
	if err != nil {
		return out, err
	}
	s.publish(out)
	if h := s.d.Services.Hooks; h != nil {
		h.Emit(ctx, contract.EventPostStatus, out)
	}
	if r := s.d.Services.Recipes; r != nil && status == "approved" && cur != "scheduled" {
		r.Fire(ctx, contract.TriggerPostApproved, id, nil)
	}
	return out, nil
}
