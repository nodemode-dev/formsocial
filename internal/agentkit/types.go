package agentkit

import "strings"

const (
	Server       = "formsocial"
	DefaultURL   = "http://127.0.0.1:8760"
	URLVar       = "FORMSOCIAL_MCP_URL"
	TokenVar     = "FORMSOCIAL_MCP_TOKEN"
	BackupSuffix = ".formsocial.bak"
	SkillName    = "formsocial-harness"
)

const (
	StatusAdded        = "added"
	StatusReplaced     = "replaced"
	StatusUnchanged    = "unchanged"
	StatusTaken        = "taken"
	StatusNotInstalled = "not_installed"
	StatusFailed       = "failed"
)

var Programs = []string{"claude", "codex", "cursor", "antigravity"}

var titles = map[string]string{
	"claude":      "Claude Code",
	"codex":       "Codex",
	"cursor":      "Cursor",
	"antigravity": "Antigravity",
}

type InstallOptions struct {
	Home     string
	URL      string
	Token    string
	Binary   string
	Programs []string
	Force    bool
	Replace  bool
	DryRun   bool
	Getenv   func(string) string
	LookPath func(string) (string, error)
}

type Result struct {
	Program string `json:"program"`
	Title   string `json:"title"`
	Path    string `json:"path"`
	Status  string `json:"status"`
	Detail  string `json:"detail"`
	Backup  string `json:"backup,omitempty"`
	Written bool   `json:"written"`
}

type Report struct {
	DryRun  bool     `json:"dry_run"`
	Results []Result `json:"results"`
}

type ToolInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

func Title(program string) string {
	if t, ok := titles[program]; ok {
		return t
	}
	return program
}

func cleanURL(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimRight(u, "/")
	u = strings.TrimSuffix(u, "/mcp")
	return strings.TrimRight(u, "/")
}
