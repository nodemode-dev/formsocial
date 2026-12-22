package agentkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
)

const (
	ManifestFormat  = "form-agent-manifest"
	ManifestVersion = 1
	ManifestPath    = "agents/manifest.json"
)

var SubSkills = []string{
	"android",
	"connect-server",
	"import-posts",
	"menus-and-titlebar",
	"mix-and-render",
	"posts-and-variants",
	"providers-and-assistant",
	"publishing",
	"recipes-and-hooks",
	"review",
	"sound-effects-and-music",
	"voice-over",
}

var DockTabs = []string{"chat", "terminal", "claude", "codex", "opencode", "grok", "cursor", "antigravity", "ollama", "termux"}

type manifestMCP struct {
	Tools         []string `json:"tools"`
	ReadOnly      []string `json:"read_only"`
	ApprovalGated []string `json:"approval_gated"`
	Transports    []string `json:"transports"`

	Launch manifestLaunch `json:"launch"`
}

type manifestLaunch struct {
	Binary string   `json:"binary"`
	Args   []string `json:"args"`
}

type manifestSkill struct {
	Name      string   `json:"name"`
	SubSkills []string `json:"sub_skills"`
}

type manifestDock struct {
	Present   bool     `json:"present"`
	Positions []string `json:"positions"`
	Tabs      []string `json:"tabs"`
}

type manifest struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	App        string          `json:"app"`
	AppVersion string          `json:"app_version"`
	MCP        manifestMCP     `json:"mcp"`
	Skills     []manifestSkill `json:"skills"`
	Dock       manifestDock    `json:"dock"`
	Extensions map[string]any  `json:"extensions"`
}

func bundledServer(path string) (string, error) {
	conf := filepath.Join(filepath.Dir(filepath.Dir(path)), "src-tauri", "tauri.conf.json")
	raw, err := os.ReadFile(conf)
	if err != nil {
		return "", err
	}
	var c struct {
		Bundle struct {
			ExternalBin []string `json:"externalBin"`
		} `json:"bundle"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", errors.New(conf + " is not valid JSON")
	}
	for _, b := range c.Bundle.ExternalBin {
		if name := filepath.Base(b); strings.HasSuffix(name, "-server") {
			return name, nil
		}
	}
	return "", errors.New(conf + " names no bundled server")
}

func Manifest(path string, tools []ToolInfo) ([]byte, error) {
	program, err := bundledServer(path)
	if err != nil {
		return nil, err
	}
	names := []string{}
	ro := []string{}
	seen := map[string]bool{}
	for _, t := range tools {
		if t.Name == "" {
			return nil, errors.New("a tool has no name")
		}
		if seen[t.Name] {
			return nil, errors.New("the tool " + t.Name + " is listed twice")
		}
		seen[t.Name] = true
		names = append(names, t.Name)
		if t.ReadOnly {
			ro = append(ro, t.Name)
		}
	}
	sort.Strings(names)
	sort.Strings(ro)
	m := manifest{
		Format:     ManifestFormat,
		Version:    ManifestVersion,
		App:        "formsocial",
		AppVersion: app.Version,
		MCP:        manifestMCP{Tools: names, ReadOnly: ro, ApprovalGated: []string{}, Transports: []string{"http", "stdio"}, Launch: manifestLaunch{Binary: program, Args: []string{"run", "mcp"}}},
		Skills:     []manifestSkill{{Name: SkillName, SubSkills: append([]string{}, SubSkills...)}},
		Dock:       manifestDock{Present: true, Positions: []string{"bottom", "right"}, Tabs: append([]string{}, DockTabs...)},
	}
	raw, err := encode(m)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func Write(path string, tools []ToolInfo) error {
	raw, err := Manifest(path, tools)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func Check(path string, tools []ToolInfo) error {
	want, err := Manifest(path, tools)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(path)
	if err != nil {
		return errors.New(path + " cannot be read. Run formsocial agents manifest to write it.")
	}
	if err := checkSkills(path); err != nil {
		return err
	}
	if bytes.Equal(have, want) {
		return nil
	}
	return errors.New(path + " is out of date" + difference(have, want) + ". Run formsocial agents manifest to rewrite it.")
}

func checkSkills(path string) error {
	root := filepath.Dir(filepath.Dir(path))
	dir := filepath.Join(root, ".claude", "skills", SkillName, "sub-skills")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	found := []string{}
	for _, e := range entries {
		if e.IsDir() {
			found = append(found, e.Name())
		}
	}
	sort.Strings(found)
	want := append([]string{}, SubSkills...)
	sort.Strings(want)
	if strings.Join(found, ",") != strings.Join(want, ",") {
		return errors.New("the sub-skill folders (" + strings.Join(found, ", ") + ") do not match the list in internal/agentkit (" + strings.Join(want, ", ") + "). Change one so they agree.")
	}
	return nil
}

func difference(have, want []byte) string {
	var h, w manifest
	if json.Unmarshal(have, &h) != nil {
		return " (it is not valid JSON)"
	}
	if json.Unmarshal(want, &w) != nil {
		return ""
	}
	old := map[string]bool{}
	for _, n := range h.MCP.Tools {
		old[n] = true
	}
	cur := map[string]bool{}
	var added, gone []string
	for _, n := range w.MCP.Tools {
		cur[n] = true
		if !old[n] {
			added = append(added, n)
		}
	}
	for _, n := range h.MCP.Tools {
		if !cur[n] {
			gone = append(gone, n)
		}
	}
	out := ""
	if len(added) > 0 {
		out += "; missing tools: " + strings.Join(added, ", ")
	}
	if len(gone) > 0 {
		out += "; tools no longer offered: " + strings.Join(gone, ", ")
	}
	if h.AppVersion != w.AppVersion {
		out += "; app version is " + h.AppVersion + " but the app is " + w.AppVersion
	}
	return out
}
