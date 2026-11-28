package render

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	printFile     = "print.txt"
	unchangedNote = "Nothing changed since the last render."
)

type forceBody struct {
	Force bool `json:"force"`
}

type unchangedView struct {
	Render    contract.Render `json:"render"`
	Unchanged bool            `json:"unchanged"`
	Note      string          `json:"note"`
}

func readForce(w http.ResponseWriter, r *http.Request) (bool, error) {
	if r.ContentLength == 0 {
		return false, nil
	}
	var b forceBody
	err := httpx.Decode(w, r, &b)
	var f *httpx.Failure
	if errors.As(err, &f) && f.Code == "empty_body" {
		return false, nil
	}
	return b.Force, err
}

func (s *Service) print(ctx context.Context, m contract.Mix, sourceAssetID string) string {
	chosen := []string{}
	if m.ScriptID != "" && s.d.Services.Scripts != nil {
		if sc, err := s.d.Services.Scripts.Get(ctx, m.ScriptID); err == nil {
			for _, b := range sc.Beats {
				chosen = append(chosen, b.ID+"="+b.TakeID)
			}
		}
	}
	raw, _ := json.Marshal(struct {
		Source string
		Mix    contract.Mix
		Chosen []string
	}{sourceAssetID, m, chosen})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Service) keepPrint(id, print string) {
	if print == "" {
		return
	}
	dir := s.renderDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, printFile), []byte(print), 0o600)
}

func (s *Service) unchanged(ctx context.Context, postID, sourceAssetID string) (contract.Render, bool, error) {
	var id, status string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT id, status FROM renders WHERE post_id = ? AND source_asset_id = ?`, postID, sourceAssetID).Scan(&id, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return contract.Render{}, false, nil
	}
	if err != nil || status != "ready" {
		return contract.Render{}, false, err
	}
	r, err := s.getRender(ctx, id)
	if err != nil || r.OutputAssetID == "" {
		return r, false, err
	}
	if _, err := s.d.Services.Media.Get(ctx, r.OutputAssetID); err != nil {
		return r, false, nil
	}
	stored, err := os.ReadFile(filepath.Join(s.renderDir(id), printFile))
	if err != nil {
		return r, false, nil
	}
	m, err := s.Mix(ctx, postID)
	if err != nil || len(m.Layers) == 0 {
		return r, false, nil
	}
	if string(stored) != s.print(ctx, m, sourceAssetID) {
		return r, false, nil
	}
	s.afterReady(ctx, postID, m.ScriptID)
	return r, true, nil
}

func (s *Service) renderPostUnlessSame(ctx context.Context, postID string, force bool) ([]contract.Job, []unchangedView, error) {
	jobs, same := []contract.Job{}, []unchangedView{}
	p, err := s.d.Services.Posts.Get(ctx, postID)
	if err != nil {
		return jobs, same, err
	}
	list := clips(p)
	if len(list) == 0 {
		return jobs, same, httpx.Fail(http.StatusConflict, "no_clips", "This post has no video clips to put the audio into. Attach a clip first.")
	}
	for _, a := range list {
		if !force {
			r, ok, err := s.unchanged(ctx, postID, a.ID)
			if err != nil {
				return jobs, same, err
			}
			if ok {
				same = append(same, unchangedView{Render: r, Unchanged: true, Note: unchangedNote})
				continue
			}
		}
		j, err := s.RenderAsset(ctx, postID, a.ID)
		if err != nil {
			return jobs, same, err
		}
		jobs = append(jobs, j)
	}
	return jobs, same, nil
}
