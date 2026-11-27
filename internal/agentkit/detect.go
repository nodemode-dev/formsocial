package agentkit

import (
	"os"
	"os/exec"
	"path/filepath"
)

type place struct {
	path  string
	names []string
	dirs  []string
}

func places(home string, getenv func(string) string) map[string]place {
	codexHome := getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	return map[string]place{
		"claude": {
			path:  filepath.Join(home, ".claude.json"),
			names: []string{"claude"},
			dirs:  []string{filepath.Join(home, ".claude")},
		},
		"codex": {
			path:  filepath.Join(codexHome, "config.toml"),
			names: []string{"codex"},
			dirs:  []string{codexHome},
		},
		"cursor": {
			path:  filepath.Join(home, ".cursor", "mcp.json"),
			names: []string{"cursor-agent"},
			dirs:  []string{filepath.Join(home, ".cursor")},
		},
		"antigravity": {
			path:  filepath.Join(home, ".gemini", "config", "mcp_config.json"),
			names: []string{"agy"},
			dirs:  []string{filepath.Join(home, ".gemini")},
		},
	}
}

func installed(p place, look func(string) (string, error)) bool {
	for _, n := range p.names {
		if _, err := look(n); err == nil {
			return true
		}
	}
	for _, d := range p.dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func defaults(o InstallOptions) (InstallOptions, error) {
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.Home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return o, err
		}
		o.Home = h
	}
	if o.URL == "" {
		o.URL = o.Getenv(URLVar)
	}
	if o.URL == "" {
		o.URL = DefaultURL
	}
	o.URL = cleanURL(o.URL)
	if o.Binary == "" {
		o.Binary = Server
	}
	if len(o.Programs) == 0 {
		o.Programs = Programs
	}
	return o, nil
}
