package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nodemode-dev/formsocial/internal/agentkit"
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/mcp"
)

const (
	mcpURLVar     = "FORMSOCIAL_MCP_URL"
	mcpTokenVar   = "FORMSOCIAL_MCP_TOKEN"
	mcpDefaultURL = "http://127.0.0.1:8760"
	manifestPath  = "agents/manifest.json"
)

const agentsUsage = `formsocial agents

  formsocial agents install [--dry-run]   add FormSocial's MCP server to each agent program found on this computer
  formsocial agents manifest              write agents/manifest.json from the tool list
  formsocial agents manifest --check      say whether agents/manifest.json matches the tool list
`

func mcpAddress() string {
	if v := os.Getenv(mcpURLVar); v != "" {
		return v
	}
	return mcpDefaultURL
}

func serveMCP() error {
	token := os.Getenv(mcpTokenVar)
	if token == "" {
		return errors.New("set " + mcpTokenVar + " to a FormSocial token first. Make one in Preferences, Agents, or with POST /api/auth/tokens while signed in")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return mcp.ServeStdio(ctx, os.Stdin, os.Stdout, mcpAddress(), token)
}

func toolList() ([]agentkit.ToolInfo, error) {
	svc, err := mcp.New(&app.Deps{Services: &contract.Services{}})
	if err != nil {
		return nil, err
	}
	var out []agentkit.ToolInfo
	for _, t := range svc.Tools() {
		out = append(out, agentkit.ToolInfo{Name: t.Name, Title: t.Title, Description: t.Description, ReadOnly: t.ReadOnly})
	}
	return out, nil
}

func agents(args []string) error {
	if len(args) == 0 {
		fmt.Print(agentsUsage)
		return nil
	}
	flag := ""
	if len(args) > 1 {
		flag = args[1]
	}
	switch args[0] {
	case "install":
		if flag != "" && flag != "--dry-run" {
			return fmt.Errorf("unknown option %q for agents install", flag)
		}
		report, err := agentkit.Install(context.Background(), agentkit.InstallOptions{URL: mcpAddress(), DryRun: flag == "--dry-run"})
		if err != nil {
			return err
		}
		if report.DryRun {
			fmt.Println("Dry run: nothing was written.")
		}
		for _, r := range report.Results {
			fmt.Printf("%-12s %-10s %s\n             %s\n", r.Title, r.Status, r.Path, r.Detail)
		}
		return nil
	case "manifest":
		tools, err := toolList()
		if err != nil {
			return err
		}
		if flag == "--check" {
			if err := agentkit.Check(manifestPath, tools); err != nil {
				return err
			}
			fmt.Printf("%s matches the %d tools.\n", manifestPath, len(tools))
			return nil
		}
		if flag != "" {
			return fmt.Errorf("unknown option %q for agents manifest", flag)
		}
		if err := agentkit.Write(manifestPath, tools); err != nil {
			return err
		}
		fmt.Printf("wrote %s with %d tools.\n", manifestPath, len(tools))
		return nil
	}
	return fmt.Errorf("unknown agents command %q", args[0])
}
