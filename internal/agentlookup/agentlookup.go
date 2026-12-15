package agentlookup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const Version = "1.2.0"

type Program struct {
	Title          string
	Names          []string
	Setting        string
	Install        string
	InstallWindows string
	Home           []string
	Windows        []string
	MacFiles       []string
	WindowsSearch  []string
	Real           map[string]string
	Probe          string
	Note           string
}

var Order = []string{"claude", "codex", "opencode", "grok", "cursor", "antigravity"}

var Programs = map[string]Program{
	"claude": {Title: "Claude Code", Names: []string{"claude"}, Setting: "claudeBin",
		Install: "curl -fsSL https://claude.ai/install.sh | bash", InstallWindows: "irm https://claude.ai/install.ps1 | iex",
		Home: []string{".claude/local", ".claude/bin"}, Windows: []string{"home:.claude/local", "home:.claude/bin", "local:Programs/claude", "roaming:Programs/claude"}},
	"codex": {Title: "Codex", Names: []string{"codex"}, Setting: "codexBin", Install: "npm install -g @openai/codex",
		Windows: []string{"local:Programs/OpenAI/Codex/bin"}, MacFiles: []string{"Codex.app/Contents/Resources/codex", "Codex.app/Contents/Resources/bin/codex"}},
	"opencode": {Title: "OpenCode", Names: []string{"opencode"}, Setting: "opencodeBin", Install: "curl -fsSL https://opencode.ai/install | bash",
		InstallWindows: "npm install -g opencode-ai", Home: []string{".opencode/bin"}, Windows: []string{"home:.opencode/bin"}},
	"cursor": {Title: "Cursor", Names: []string{"cursor-agent", "agent", "cursor"}, Setting: "cursorBin", Install: "curl https://cursor.com/install -fsS | bash",
		InstallWindows: "irm 'https://cursor.com/install?win32=true' | iex", Home: []string{".local/share/cursor-agent/versions/*"}, Windows: []string{"local:cursor-agent"}, Real: map[string]string{"agent": "cursor"}},
	"antigravity": {Title: "Antigravity", Names: []string{"agy", "antigravity"}, Setting: "antigravityBin",
		Install: "curl -fsSL https://antigravity.google/cli/install.sh | bash", InstallWindows: "irm https://antigravity.google/cli/install.ps1 | iex",
		WindowsSearch: []string{"antigravity", "agy"}},
	"grok": {Title: "Grok Build", Names: []string{"grok"}, Setting: "grokBin",
		Install: "curl -fsSL https://x.ai/cli/install.sh | bash", InstallWindows: "irm https://x.ai/cli/install.ps1 | iex",
		Home: []string{".grok/bin"}, Windows: []string{"home:.grok/bin", "local:Programs/grok"}},
}

var KeepEnv = map[string]bool{"CLAUDE_CODE_OAUTH_TOKEN": true, "CLAUDE_CODE_USE_BEDROCK": true, "CLAUDE_CODE_USE_VERTEX": true, "CLAUDE_CONFIG_DIR": true}

var libraryVars = []string{"LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH"}

var windowsEndings = []string{".exe", ".cmd", ".bat"}

const mark = "__FORM_AGENT_LOOKUP__"

const envHint = "use -[v]S to pass options"

var how = map[string]string{"setting": "your setting", "override": "the development override", "path": "the engine's PATH", "folder": "a known install folder", "shell": "your shell's PATH", "http": "its web address"}

const retry = 60 * time.Second

type kept struct {
	state   string
	version string
	err     string
	at      time.Time
}

var (
	lock  sync.Mutex
	shell struct {
		set  bool
		path []string
		note string
		at   time.Time
	}
	checked = map[string]kept{}
)

type Found struct {
	Program string
	Title   string
	Path    string
	How     string
	State   string
	Version string
	Error   string
	Looked  []string
}

type Query struct {
	Setting      *string
	OverrideVars []string
	Env          []string
	Home         string
	Platform     string
	ShellTimeout time.Duration
	Fresh        bool
}

type Child struct {
	Path         string
	Base         []string
	Extra        []string
	Front        []string
	Home         string
	Platform     string
	ShellTimeout time.Duration
	Keep         map[string]bool
}

type Status struct {
	Installed bool     `json:"installed"`
	Path      *string  `json:"path"`
	Version   *string  `json:"version"`
	Finding   string   `json:"finding"`
	How       string   `json:"how"`
	Looked    []string `json:"looked"`
	Error     string   `json:"error"`
	Said      string   `json:"said"`
}

func Register(key string, p Program) {
	lock.Lock()
	defer lock.Unlock()
	if _, ok := Programs[key]; !ok {
		Order = append(Order, key)
	}
	Programs[key] = p
}

func Install(program, platform string) string {
	spec := Programs[program]
	if Windows(platform) && spec.InstallWindows != "" {
		return spec.InstallWindows
	}
	return spec.Install
}

func InstallArgv(program string, env []string, platform string) []string {
	line := Install(program, platform)
	if line == "" {
		return nil
	}
	if Windows(platform) {
		return []string{"powershell.exe", "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", line}
	}
	return []string{LoginShell(env, platform), "-l", "-c", line}
}

func Forget() {
	lock.Lock()
	defer lock.Unlock()
	shell.set, shell.path, shell.note = false, nil, ""
	checked = map[string]kept{}
}

func system(platform string) string {
	if platform == "" {
		return runtime.GOOS
	}
	return platform
}

func Windows(platform string) bool { return strings.HasPrefix(system(platform), "win") }

func environ(env []string) []string {
	if env == nil {
		return os.Environ()
	}
	return env
}

func get(env []string, key string) string {
	value := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			value = v
		}
	}
	return value
}

func has(env []string, key string) bool {
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); ok && k == key {
			return true
		}
	}
	return false
}

func homeOf(home string) string {
	if home != "" {
		return home
	}
	h, _ := os.UserHomeDir()
	return h
}

func expand(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return filepath.Join(homeOf(""), path[1:])
	}
	return path
}

func Runnable(path, platform string) bool {
	st, err := os.Stat(expand(path))
	return err == nil && st.Mode().IsRegular() && (Windows(platform) || st.Mode()&0o111 != 0)
}

func Short(path, home string) string {
	base := homeOf(home)
	sep := string(os.PathSeparator)
	if base != "" && base != sep && (path == base || strings.HasPrefix(path, base+sep)) {
		return "~" + path[len(base):]
	}
	return path
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
