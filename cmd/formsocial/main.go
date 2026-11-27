package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	formsocial "github.com/nodemode-dev/formsocial"
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/server"
)

const usage = `formsocial %s

  formsocial              start the server (the same as: formsocial serve)
  formsocial version      print the version
  formsocial where        print the address, the data folder and the settings it reads
  formsocial mcp          the MCP server over stdio (arrives with the MCP slice)
  formsocial agents ...   agent setup: install, manifest (arrives with the agent kit slice)
`

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	deps, modules, err := server.Build(ctx, cfg, formsocial.Dist(), formsocial.Notice(), log)
	if err != nil {
		return err
	}
	defer deps.Store.Close()
	return app.Run(ctx, deps, modules)
}

func where() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	fmt.Printf("address   http://%s\ndata      %s\ndatabase  %s\nkey file  %s\n\nsettings read from the environment:\n", cfg.Addr, cfg.DataDir, cfg.DBPath(), cfg.KeyFile)
	for _, v := range config.Vars {
		state := "default"
		if os.Getenv(v.Name) != "" {
			state = "set"
		}
		fmt.Printf("  %-24s %-8s %s\n", v.Name, state, v.Help)
	}
	return nil
}

func main() {
	verb := "serve"
	if len(os.Args) > 1 {
		verb = os.Args[1]
	}
	var err error
	switch verb {
	case "serve":
		err = serve()
	case "version", "--version", "-v":
		fmt.Printf("formsocial %s\n", app.Version)
	case "where":
		err = where()
	case "mcp", "agents":
		fmt.Fprintf(os.Stderr, "formsocial %s: this part is not built yet in %s\n", verb, app.Version)
		os.Exit(2)
	case "help", "--help", "-h":
		fmt.Printf(usage, app.Version)
	default:
		fmt.Fprintf(os.Stderr, "formsocial: unknown command %q\n\n", verb)
		fmt.Fprintf(os.Stderr, usage, app.Version)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "formsocial:", err)
		os.Exit(1)
	}
}
