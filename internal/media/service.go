package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Service struct {
	d  *app.Deps
	mu sync.Mutex
}

var _ contract.Media = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

func (s *Service) ImportFile(ctx context.Context, path, name, source string) (contract.Asset, error) {
	a, _, err := s.ImportFileWarn(ctx, path, name, source)
	return a, err
}

func (s *Service) ImportFileWarn(ctx context.Context, path, name, source string) (contract.Asset, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return contract.Asset{}, "", httpx.Fail(http.StatusNotFound, "file_missing", "that file cannot be opened on the server")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return contract.Asset{}, "", httpx.Fail(http.StatusBadRequest, "not_a_file", "that path is not a file")
	}
	if name == "" {
		name = filepath.Base(path)
	}
	if source == "" {
		source = "import"
	}
	return s.ImportReaderWarn(ctx, f, name, source)
}

func (s *Service) ImportReader(ctx context.Context, r io.Reader, name, source string) (contract.Asset, error) {
	a, _, err := s.ImportReaderWarn(ctx, r, name, source)
	return a, err
}

func (s *Service) ImportReaderWarn(ctx context.Context, r io.Reader, name, source string) (contract.Asset, string, error) {
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	switch source {
	case "upload", "import", "render", "generated":
	case "":
		source = "upload"
	default:
		return contract.Asset{}, "", httpx.Fail(http.StatusBadRequest, "bad_source", "the source must be upload, import, render or generated")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > 12 || strings.ContainsAny(ext, " /\\") {
		ext = ""
	}
	tmpDir := filepath.Join(s.d.Config.MediaDir(), "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return contract.Asset{}, "", err
	}
	id := store.NewID()
	tmp := filepath.Join(tmpDir, id+ext)
	size, sum, err := copyHashed(tmp, r)
	if err != nil {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", err
	}
	if size == 0 {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", httpx.Fail(http.StatusBadRequest, "empty_file", "that file is empty")
	}
	a := contract.Asset{ID: id, Name: name, Bytes: size, SHA256: sum, Source: source, Kind: kindFromExt(ext)}
	warn, err := s.probe(ctx, tmp, &a)
	if err != nil {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", httpx.Fail(http.StatusUnsupportedMediaType, "unreadable_media", "that file could not be read as media. It may be damaged")
	}
	if a.Kind == "" {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", httpx.Fail(http.StatusUnsupportedMediaType, "unknown_kind", "that file is not a video, image or audio file")
	}
	a.Mime = mimeFor(ext, a.Kind)
	dir := filepath.Join(s.d.Config.MediaDir(), id[:2])
	final := filepath.Join(dir, id+ext)
	poster := ""

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok, err := s.bySHA(ctx, sum); err != nil {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", err
	} else if ok {
		_ = os.Remove(tmp)
		return existing, warn, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return contract.Asset{}, "", err
	}
	if a.Kind == "video" && warn == "" {
		p := filepath.Join(dir, id+".poster.jpg")
		if err := s.makePoster(ctx, final, p, a.DurationMS); err == nil {
			_ = os.Chmod(p, 0o600)
			poster = p
		} else {
			_ = os.Remove(p)
		}
	}
	a.CreatedAt = store.Now()
	_, err = s.d.Store.Write.ExecContext(ctx, `INSERT INTO assets (id, kind, name, path, mime, bytes, sha256, width, height, aspect, duration_ms, fps, vcodec, acodec, has_audio, poster_path, source, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.Kind, a.Name, s.stored(final), a.Mime, a.Bytes, a.SHA256, a.Width, a.Height, a.Aspect, a.DurationMS, a.FPS, a.VCodec, a.ACodec, boolInt(a.HasAudio), s.stored(poster), a.Source, a.CreatedAt)
	if err != nil {
		_ = os.Remove(final)
		if poster != "" {
			_ = os.Remove(poster)
		}
		return contract.Asset{}, "", err
	}
	s.d.Services.Events.Publish(contract.TopicAsset, map[string]any{"change": "added", "asset": a})
	return a, warn, nil
}

func copyHashed(path string, r io.Reader) (int64, string, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Service) Get(ctx context.Context, id string) (contract.Asset, error) {
	a, err := scanAsset(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+assetColumns+` FROM assets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, httpx.Fail(http.StatusNotFound, "not_found", "there is no such file in the library")
	}
	return a, err
}

func (s *Service) bySHA(ctx context.Context, sum string) (contract.Asset, bool, error) {
	a, err := scanAsset(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+assetColumns+` FROM assets WHERE sha256 = ? ORDER BY created_at LIMIT 1`, sum))
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

func (s *Service) FindByName(ctx context.Context, name string) (contract.Asset, bool, error) {
	a, err := scanAsset(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+assetColumns+` FROM assets WHERE name = ? ORDER BY created_at DESC, id DESC LIMIT 1`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

func (s *Service) List(ctx context.Context, kind string, limit int, after string) ([]contract.Asset, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT ` + assetColumns + ` FROM assets WHERE 1 = 1`
	args := []any{}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	if after != "" {
		q += ` AND (created_at, id) < (SELECT created_at, id FROM assets WHERE id = ?)`
		args = append(args, after)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.d.Store.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) Path(ctx context.Context, id string) (string, error) {
	var p string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT path FROM assets WHERE id = ?`, id).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.Fail(http.StatusNotFound, "not_found", "there is no such file in the library")
	}
	return s.resolve(p), err
}

func (s *Service) stored(p string) string {
	if p == "" {
		return ""
	}
	rel, err := filepath.Rel(s.d.Config.DataDir, p)
	if err != nil || !filepath.IsLocal(rel) {
		return p
	}
	return filepath.ToSlash(rel)
}

func (s *Service) resolve(p string) string {
	if p == "" {
		return ""
	}
	full := p
	if !filepath.IsAbs(p) && filepath.IsLocal(filepath.FromSlash(p)) {
		full = filepath.Join(s.d.Config.DataDir, filepath.FromSlash(p))
	}
	if _, err := os.Stat(full); err == nil {
		return full
	}
	parts := strings.Split(strings.ReplaceAll(p, "\\", "/"), "/")
	if n := len(parts); n >= 3 && parts[n-3] == "media" {
		moved := filepath.Join(s.d.Config.MediaDir(), parts[n-2], parts[n-1])
		if _, err := os.Stat(moved); err == nil {
			return moved
		}
	}
	return full
}

func (s *Service) PosterPath(ctx context.Context, id string) (string, error) {
	var p string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT poster_path FROM assets WHERE id = ?`, id).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.Fail(http.StatusNotFound, "not_found", "there is no such file in the library")
	}
	return s.resolve(p), err
}

func (s *Service) uses(ctx context.Context, id string) ([]string, error) {
	checks := []struct{ label, sql string }{
		{"a post", `SELECT COUNT(*) FROM post_assets WHERE asset_id = ?`},
		{"a platform version of a post", `SELECT COUNT(*) FROM post_variants WHERE asset_id = ?`},
		{"a voice, sound or music take", `SELECT COUNT(*) FROM takes WHERE asset_id = ?`},
		{"a render", `SELECT COUNT(*) FROM renders WHERE source_asset_id = ? OR output_asset_id = ?`},
	}
	var used []string
	for _, c := range checks {
		var n int
		args := []any{id}
		if strings.Count(c.sql, "?") == 2 {
			args = append(args, id)
		}
		if err := s.d.Store.Read.QueryRowContext(ctx, c.sql, args...).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			used = append(used, c.label)
		}
	}
	return used, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	a, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	used, err := s.uses(ctx, id)
	if err != nil {
		return err
	}
	if len(used) > 0 {
		return httpx.Fail(http.StatusConflict, "in_use", fmt.Sprintf("this file is still used by %s. Remove it there first, then delete it.", strings.Join(used, ", ")))
	}
	var path, poster string
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT path, poster_path FROM assets WHERE id = ?`, id).Scan(&path, &poster); err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM assets WHERE id = ?`, id); err != nil {
		return err
	}
	_ = os.Remove(s.resolve(path))
	if poster != "" {
		_ = os.Remove(s.resolve(poster))
	}
	s.d.Services.Events.Publish(contract.TopicAsset, map[string]any{"change": "deleted", "asset": a})
	return nil
}
