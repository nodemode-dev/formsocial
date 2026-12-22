package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	formsocial "github.com/nodemode-dev/formsocial"
	"github.com/nodemode-dev/formsocial/internal/agentkit"
	"github.com/nodemode-dev/formsocial/internal/mcp"
)

const (
	mcpURLVar     = "FORMSOCIAL_MCP_URL"
	mcpTokenVar   = "FORMSOCIAL_MCP_TOKEN"
	mcpDefaultURL = "http://127.0.0.1:8790"
	manifestPath  = "agents/manifest.json"
)

const agentsUsage = `formsocial agents

  formsocial agents install [--dry-run]   add FormSocial's MCP server to each agent program found on this computer
  formsocial agents skills [folder] [--replace] [--dry-run]
                                          write the formsocial-harness skills pack into a project folder (default: this one)
  formsocial agents manifest              write agents/manifest.json from the tool list
  formsocial agents manifest --check      say whether agents/manifest.json matches the tool list
`

func mcpAddress() string {
	if v := os.Getenv(mcpURLVar); v != "" {
		return v
	}
	return mcpDefaultURL
}

func mcpWords(args []string) ([]string, bool) {
	switch {
	case len(args) > 0 && (args[0] == "mcp" || args[0] == "--mcp"):
		return args[1:], true
	case len(args) > 1 && args[0] == "run" && args[1] == "mcp":
		return args[2:], true
	}
	return nil, false
}

func serveMCP(rest []string) error {
	if len(rest) > 0 && rest[0] == "--check" {
		svc, err := mcp.Alone()
		if err != nil {
			return err
		}
		return svc.CheckLine(os.Stdout)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return mcp.ServeStdio(ctx, os.Stdin, os.Stdout, mcpAddress(), os.Getenv(mcpTokenVar))
}

func toolList() ([]agentkit.ToolInfo, error) {
	svc, err := mcp.Alone()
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
	case "skills":
		dest, replace, dry := ".", false, false
		for _, a := range args[1:] {
			switch a {
			case "--replace":
				replace = true
			case "--dry-run":
				dry = true
			default:
				if len(a) > 0 && a[0] == '-' {
					return fmt.Errorf("unknown option %q for agents skills", a)
				}
				dest = a
			}
		}
		rep, err := agentkit.WriteSkills(formsocial.Skills(), dest, replace, dry)
		if err != nil {
			return err
		}
		if dry {
			fmt.Println("Dry run: nothing was written.")
		}
		for _, f := range rep.Folders {
			fmt.Println(f)
		}
		fmt.Printf("%d written, %d already the same, %d kept because they differ.\n", len(rep.Written), rep.Same, len(rep.Kept))
		for _, k := range rep.Kept {
			fmt.Println("  kept " + k)
		}
		if len(rep.Kept) > 0 {
			fmt.Println("Run again with --replace to overwrite the kept files.")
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
