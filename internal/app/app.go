package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Deps struct {
	Config   config.Config
	Store    *store.Store
	Log      *slog.Logger
	Dist     fs.FS
	Notice   string
	Services *contract.Services
}

type Module interface {
	ID() string
	Mount(r *httpx.Router, d *Deps) error
}

type Stopper interface {
	Stop()
}

const (
	shutdownGrace     = 15 * time.Second
	readHeaderTimeout = 10 * time.Second
)

func followParent(ctx context.Context, log *slog.Logger) context.Context {
	ctx, cancel := context.WithCancel(ctx)
	parent := os.Getppid()
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if os.Getppid() != parent {
					log.Warn("the desktop app is gone, stopping")
					cancel()
					return
				}
			}
		}
	}()
	return ctx
}

func Run(ctx context.Context, d *Deps, modules []Module) error {
	if d.Config.Desktop() {
		ctx = followParent(ctx, d.Log)
	}
	r := httpx.NewRouter(d.Log)
	seen := map[string]bool{}
	for _, m := range modules {
		if seen[m.ID()] {
			return fmt.Errorf("module %q registered twice", m.ID())
		}
		seen[m.ID()] = true
		if err := m.Mount(r, d); err != nil {
			return fmt.Errorf("module %q: %w", m.ID(), err)
		}
	}
	srv := &http.Server{
		Handler:           r.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(d.Log.Handler(), slog.LevelWarn),
	}
	for _, m := range modules {
		if s, ok := m.(Stopper); ok {
			srv.RegisterOnShutdown(s.Stop)
		}
	}
	ln, err := net.Listen("tcp", d.Config.Addr)
	if err != nil && d.Config.Desktop() {
		d.Log.Warn("the usual port is busy, using a free one", "addr", d.Config.Addr, "err", err)
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return fmt.Errorf("cannot listen on %s: %w", d.Config.Addr, err)
	}
	if d.Config.Desktop() {
		d.Config.Addr = ln.Addr().String()
	}
	d.Log.Info("formsocial is serving", "addr", "http://"+ln.Addr().String(), "version", Version, "modules", len(modules))
	if d.Config.Desktop() {
		fmt.Printf("%s%s\n", config.WindowKeyLine, d.Config.DesktopKey)
		fmt.Printf("%s%s\n", config.ReadyLine, ln.Addr().String())
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	return srv.Shutdown(stop)
}

type health struct{}

func Health() Module { return health{} }

func (health) ID() string { return "health" }

func (health) Mount(r *httpx.Router, d *Deps) error {
	r.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "name": Name, "version": Version})
	})
	r.HandleFunc("GET /api/about", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]any{"name": Name, "version": Version, "licence": "GPL-3.0-only", "notice": d.Notice})
	})
	return nil
}
