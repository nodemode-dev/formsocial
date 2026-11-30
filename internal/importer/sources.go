package importer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	TopicSource   = "source"
	watchEvery    = 30 * time.Second
	maxWalkFiles  = 20000
	kindFolder    = "social-folder"
	kindScripts   = "vo-scripts"
	kindPostKit   = "post-kit"
	sourceColumns = `id, kind, path, auto, fingerprint, synced_at, report, error, created_at`
)

var kindOrder = map[string]int{kindFolder: 0, kindScripts: 1, kindPostKit: 2}

type Source struct {
	ID          string                 `json:"id"`
	Kind        string                 `json:"kind"`
	Path        string                 `json:"path"`
	Auto        bool                   `json:"auto"`
	Fingerprint string                 `json:"-"`
	SyncedAt    int64                  `json:"synced_at"`
	Report      *contract.ImportReport `json:"report"`
	Error       string                 `json:"error"`
	Missing     bool                   `json:"missing"`
	CreatedAt   int64                  `json:"created_at"`
}

func scanSource(row interface{ Scan(...any) error }) (Source, error) {
	var s Source
	var auto int
	var report string
	if err := row.Scan(&s.ID, &s.Kind, &s.Path, &auto, &s.Fingerprint, &s.SyncedAt, &report, &s.Error, &s.CreatedAt); err != nil {
		return s, err
	}
	s.Auto = auto == 1
	if report != "" {
		var r contract.ImportReport
		if json.Unmarshal([]byte(report), &r) == nil {
			s.Report = &r
		}
	}
	if _, err := os.Stat(s.Path); err != nil {
		s.Missing = true
	}
	return s, nil
}

func (s *Service) Sources(ctx context.Context) ([]Source, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+sourceColumns+` FROM import_sources ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	sort.SliceStable(out, func(i, j int) bool { return kindOrder[out[i].Kind] < kindOrder[out[j].Kind] })
	return out, rows.Err()
}

func (s *Service) Source(ctx context.Context, id string) (Source, error) {
	src, err := scanSource(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM import_sources WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return src, httpx.Fail(http.StatusNotFound, "no_source", "that connected folder or file is not connected any more")
	}
	return src, err
}

func checkPath(kind, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", httpx.Fail(http.StatusBadRequest, "no_path", "choose a folder or a file first")
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		return "", httpx.Fail(http.StatusBadRequest, "not_absolute", "give the full path, starting with /")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", httpx.Fail(http.StatusBadRequest, "cannot_read", "FormSocial cannot open "+path+". Check that it is there.")
	}
	switch kind {
	case kindFolder:
		if !info.IsDir() {
			return "", httpx.Fail(http.StatusBadRequest, "not_folder", path+" is a file. The social posts source is the folder that holds the post folders.")
		}
	case kindScripts, kindPostKit:
		if info.IsDir() {
			return "", httpx.Fail(http.StatusBadRequest, "not_file", path+" is a folder. Choose the file itself.")
		}
	default:
		return "", httpx.Fail(http.StatusBadRequest, "bad_kind", "unknown kind of source: "+kind)
	}
	return path, nil
}

func (s *Service) Connect(ctx context.Context, kind, path string, auto bool) (Source, error) {
	path, err := checkPath(kind, path)
	if err != nil {
		return Source{}, err
	}
	var id string
	err = s.d.Store.Read.QueryRowContext(ctx, `SELECT id FROM import_sources WHERE kind = ? AND path = ?`, kind, path).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id = store.NewID()
		if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO import_sources (id, kind, path, auto, created_at) VALUES (?, ?, ?, ?, ?)`, id, kind, path, boolInt(auto), store.Now()); err != nil {
			return Source{}, err
		}
	case err != nil:
		return Source{}, err
	default:
		if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE import_sources SET auto = ? WHERE id = ?`, boolInt(auto), id); err != nil {
			return Source{}, err
		}
	}
	return s.Sync(ctx, id)
}

func (s *Service) SetAuto(ctx context.Context, id string, auto bool) (Source, error) {
	if _, err := s.Source(ctx, id); err != nil {
		return Source{}, err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE import_sources SET auto = ? WHERE id = ?`, boolInt(auto), id); err != nil {
		return Source{}, err
	}
	src, err := s.Source(ctx, id)
	if err == nil {
		s.tell(src)
	}
	return src, err
}

func (s *Service) Disconnect(ctx context.Context, id string) error {
	src, err := s.Source(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM import_sources WHERE id = ?`, id); err != nil {
		return err
	}
	if ev := s.d.Services.Events; ev != nil {
		ev.Publish(TopicSource, map[string]any{"id": src.ID, "removed": true})
	}
	return nil
}

func (s *Service) runKind(ctx context.Context, kind, path string) (contract.ImportReport, error) {
	switch kind {
	case kindFolder:
		return s.SocialFolder(ctx, path)
	case kindScripts:
		return s.VOScripts(ctx, path)
	case kindPostKit:
		return s.PostKit(ctx, path)
	}
	return contract.ImportReport{}, fmt.Errorf("unknown kind %q", kind)
}

func (s *Service) Sync(ctx context.Context, id string) (Source, error) {
	src, err := s.Source(ctx, id)
	if err != nil {
		return src, err
	}
	print, _ := fingerprint(src.Kind, src.Path)
	return s.syncWith(ctx, src, print)
}

func (s *Service) syncWith(ctx context.Context, src Source, print string) (Source, error) {
	s.mu.Lock()
	report, runErr := s.runKind(ctx, src.Kind, src.Path)
	s.mu.Unlock()
	bg := context.WithoutCancel(ctx)
	msg := ""
	if runErr != nil {
		msg = errorText(runErr)
		print = src.Fingerprint
	}
	raw, _ := json.Marshal(report)
	if runErr != nil && src.Report != nil {
		raw, _ = json.Marshal(src.Report)
	}
	if _, err := s.d.Store.Write.ExecContext(bg, `UPDATE import_sources SET fingerprint = ?, synced_at = ?, report = ?, error = ? WHERE id = ?`, print, store.Now(), string(raw), msg, src.ID); err != nil {
		return src, err
	}
	saved, err := s.Source(bg, src.ID)
	if err != nil {
		return saved, err
	}
	s.tell(saved)
	if runErr == nil {
		if ev := s.d.Services.Events; ev != nil {
			ev.Publish("post", map[string]any{"imported": true})
		}
	}
	return saved, nil
}

func (s *Service) tell(src Source) {
	if ev := s.d.Services.Events; ev != nil {
		ev.Publish(TopicSource, src)
	}
}

func (s *Service) watch(ctx context.Context) {
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.checkAll(ctx)
		}
	}
}

func (s *Service) checkAll(ctx context.Context) {
	list, err := s.Sources(ctx)
	if err != nil {
		s.d.Log.Warn("could not read the connected folders", "err", err)
		return
	}
	for _, src := range list {
		if ctx.Err() != nil {
			return
		}
		if !src.Auto || src.Missing {
			continue
		}
		print, err := fingerprint(src.Kind, src.Path)
		if err != nil || print == src.Fingerprint {
			continue
		}
		s.d.Log.Info("a connected source changed, importing it again", "kind", src.Kind, "path", src.Path)
		if _, err := s.syncWith(ctx, src, print); err != nil {
			s.d.Log.Warn("could not import a connected source", "path", src.Path, "err", err)
		}
	}
}

func fingerprint(kind, path string) (string, error) {
	h := sha256.New()
	if kind != kindFolder {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%d|%d", info.Size(), info.ModTime().UnixNano())
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	n := 0
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != path && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(path, p)
		fmt.Fprintf(h, "%s|%d|%d\n", rel, info.Size(), info.ModTime().UnixNano())
		n++
		if n >= maxWalkFiles {
			return filepath.SkipAll
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func errorText(err error) string {
	var f *httpx.Failure
	if errors.As(err, &f) {
		return f.Message
	}
	return err.Error()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
