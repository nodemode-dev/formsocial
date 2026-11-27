package server

import (
	"context"
	"io/fs"
	"log/slog"
	"os"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/auth"
	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/events"
	"github.com/nodemode-dev/formsocial/internal/job"
	"github.com/nodemode-dev/formsocial/internal/secrets"
	"github.com/nodemode-dev/formsocial/internal/static"
	"github.com/nodemode-dev/formsocial/internal/store"
)

func Build(ctx context.Context, cfg config.Config, dist fs.FS, notice string, log *slog.Logger) (*app.Deps, []app.Module, error) {
	for _, dir := range []string{cfg.DataDir, cfg.MediaDir(), cfg.RenderDir(), cfg.AudioDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, nil, err
		}
	}
	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, nil, err
	}
	box, err := secrets.Open(cfg.KeyFile, st)
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	hub := events.New()
	queue := job.New(st, hub)
	if err := queue.Recover(ctx); err != nil {
		st.Close()
		return nil, nil, err
	}
	authn := auth.New(st)
	services := &contract.Services{Auth: authn, Secrets: box, Jobs: queue, Events: hub}
	deps := &app.Deps{Config: cfg, Store: st, Log: log, Dist: dist, Notice: notice, Services: services}

	modules := []app.Module{
		app.Health(),
		auth.Module(authn),
		events.Module(hub),
		job.Module(queue),
	}

	modules = append(modules, static.Module())
	return deps, modules, nil
}
