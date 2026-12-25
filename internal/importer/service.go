package importer

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type Service struct {
	d      *app.Deps
	mu     sync.Mutex
	cancel context.CancelFunc
}

var _ contract.Importer = (*Service)(nil)

func New(d *app.Deps) (*Service, error) {
	return &Service{d: d}, nil
}

func (s *Service) posts() contract.Posts { return s.d.Services.Posts }

func (s *Service) media() contract.Media { return s.d.Services.Media }

func (s *Service) scripts() contract.Scripts { return s.d.Services.Scripts }

type run struct {
	contract.ImportReport
}

func newRun() *run {
	return &run{ImportReport: contract.ImportReport{Skipped: []string{}, Warnings: []string{}}}
}

func (r *run) skip(format string, args ...any) {
	r.Skipped = append(r.Skipped, fmt.Sprintf(format, args...))
}

func (r *run) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

func readText(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", httpx.Fail(http.StatusBadRequest, "no_path", "give the path of the file or folder on the server")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", httpx.Fail(http.StatusBadRequest, "cannot_read", "the server cannot read "+path+". Check that the file is there.")
	}
	return string(data), nil
}

func (s *Service) allPosts(ctx context.Context) ([]contract.Post, error) {
	return s.posts().List(ctx, contract.PostFilter{Limit: 5000})
}

func (s *Service) findPost(ctx context.Context, series, title string) (contract.Post, bool, error) {
	f := contract.PostFilter{Series: series, Limit: 200}
	for {
		list, err := s.posts().List(ctx, f)
		if err != nil {
			return contract.Post{}, false, err
		}
		for _, p := range list {
			if p.Series == series && p.Title == title {
				return p, true, nil
			}
		}
		if len(list) < f.Limit {
			return contract.Post{}, false, nil
		}
		f.After = list[len(list)-1].ID
	}
}

type appBook struct {
	byID map[string]contract.App
	next int
}

func (s *Service) loadApps(ctx context.Context) (*appBook, error) {
	list, err := s.posts().Apps(ctx)
	if err != nil {
		return nil, err
	}
	b := &appBook{byID: map[string]contract.App{}}
	for _, a := range list {
		b.byID[a.ID] = a
		if a.Position > b.next {
			b.next = a.Position
		}
	}
	return b, nil
}

func (s *Service) upsertApp(ctx context.Context, book *appBook, id, name, category string, force bool) error {
	a, ok := book.byID[id]
	if !ok {
		book.next++
		a = contract.App{ID: id, Position: book.next}
	}
	if name != "" && (force || a.Name == "" || !ok) {
		a.Name = name
	}
	if a.Name == "" {
		a.Name = id
	}
	if category != "" {
		a.Category = category
	}
	if err := s.posts().UpsertApp(ctx, a); err != nil {
		return err
	}
	book.byID[id] = a
	return nil
}
