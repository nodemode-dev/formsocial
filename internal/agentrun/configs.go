package agentrun

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	ServerName  = "formsocial"
	TabServer   = "formsocial_tab"
	ToolPrefix  = "mcp__" + TabServer
	TokenVar    = "FORMSOCIAL_MCP_TOKEN"
	MCPURLVar   = "FORMSOCIAL_MCP_URL"
	configsDir  = "agent-config"
	tabsDir     = "agent-tabs"
	agentFolder = "agent"
)

func mcpConfig(engineURL, token string) []byte {
	raw, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{TabServer: map[string]any{
		"type": "http", "url": engineURL + "/mcp", "headers": map[string]string{"Authorization": "Bearer " + token},
	}}})
	return raw
}

func writePrivate(dir, path string, raw []byte) error {
	tmp, err := os.CreateTemp(dir, ".tab-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func tabConfigFile(dataDir, key, engineURL, token string) (string, error) {
	dir := filepath.Join(dataDir, configsDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "tab-"+key+".json")
	return path, writePrivate(dir, path, mcpConfig(engineURL, token))
}

func sweepTabConfigs(dataDir string) {
	found, _ := filepath.Glob(filepath.Join(dataDir, configsDir, "tab-*.json"))
	for _, p := range found {
		_ = os.Remove(p)
	}
}

func codexArgs(engineURL string) []string {
	return []string{
		"-c", "mcp_servers." + TabServer + `.url="` + engineURL + `/mcp"`,
		"-c", "mcp_servers." + TabServer + `.bearer_token_env_var="` + TokenVar + `"`,
	}
}

func codexBareArgs(engineURL string) []string {
	return []string{
		"-c", "mcp_servers." + TabServer + ".url=" + engineURL + "/mcp",
		"-c", "mcp_servers." + TabServer + ".bearer_token_env_var=" + TokenVar,
	}
}

func cursorEntry() map[string]any {
	return map[string]any{"url": "${env:" + MCPURLVar + "}", "headers": map[string]any{"Authorization": "Bearer ${env:" + TokenVar + "}"}}
}

func cursorConfig(folder string) (string, error) {
	dir := filepath.Join(folder, ".cursor")
	path := filepath.Join(dir, "mcp.json")
	current := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &current); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	servers, _ := current["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	want, _ := json.Marshal(cursorEntry())
	if have, err := json.Marshal(servers[TabServer]); err == nil && string(have) == string(want) {
		return path, nil
	}
	servers[TabServer] = cursorEntry()
	current["mcpServers"] = servers
	raw, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return path, writePrivate(dir, path, raw)
}

func antigravityFile(folder string) string {
	return filepath.Join(folder, ".agents", "mcp_config.json")
}

func antigravityEntry(engineURL, token string) map[string]any {
	return map[string]any{"serverUrl": engineURL + "/mcp", "headers": map[string]any{"Authorization": "Bearer " + token}}
}

func grokFile(folder string) string {
	return filepath.Join(folder, ".mcp.json")
}

func grokEntry(engineURL, token string) map[string]any {
	return map[string]any{"type": "http", "url": engineURL + "/mcp", "headers": map[string]any{"Authorization": "Bearer " + token}}
}

func opencodeFile(folder string) string {
	return filepath.Join(folder, "opencode.json")
}

func opencodeEntry(engineURL, token string) map[string]any {
	return map[string]any{"type": "remote", "url": engineURL + "/mcp", "enabled": true, "headers": map[string]any{"Authorization": "Bearer " + token}}
}

type tabKind struct {
	name  string
	title string
	key   string
	file  func(folder string) string
	entry func(engineURL, token string) map[string]any
}

func (k tabKind) servers() string {
	if k.key != "" {
		return k.key
	}
	return "mcpServers"
}

var fileKinds = map[string]tabKind{
	"antigravity": {name: "antigravity", title: "Antigravity", file: antigravityFile, entry: antigravityEntry},
	"grok":        {name: "grok", title: "Grok Build", file: grokFile, entry: grokEntry},
	"opencode":    {name: "opencode", title: "OpenCode", key: "mcp", file: opencodeFile, entry: opencodeEntry},
}

func tabServers(k tabKind, path string) (map[string]any, map[string]any, error) {
	current := map[string]any{}
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	if err == nil {
		if err := json.Unmarshal(raw, &current); err != nil {
			return nil, nil, unreadable(k, path)
		}
	}
	servers, isMap := current[k.servers()].(map[string]any)
	if _, held := current[k.servers()]; held && !isMap {
		return nil, nil, unreadable(k, path)
	}
	if servers == nil {
		servers = map[string]any{}
	}
	return current, servers, nil
}

func unreadable(k tabKind, path string) error {
	return fmt.Errorf("%s is not an MCP servers file FormSocial can read, so it was left alone and the %s tab was not opened", path, k.title)
}

func tabFolder(dataDir string, k tabKind, key string) (string, error) {
	folder := filepath.Join(dataDir, tabsDir, k.name, key)
	return folder, os.MkdirAll(folder, 0o700)
}

func tabConfig(k tabKind, folder, engineURL, token string) (string, error) {
	path := k.file(folder)
	current, servers, err := tabServers(k, path)
	if err != nil {
		return "", err
	}
	servers[TabServer] = k.entry(engineURL, token)
	current[k.servers()] = servers
	raw, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return path, writePrivate(dir, path, raw)
}

func tabForget(k tabKind, folder, token string) {
	path := k.file(folder)
	current, servers, err := tabServers(k, path)
	if err != nil {
		return
	}
	entry, _ := servers[TabServer].(map[string]any)
	headers, _ := entry["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer "+token {
		return
	}
	delete(servers, TabServer)
	if len(servers) == 0 && len(current) == 1 {
		_ = os.Remove(path)
		_ = os.Remove(filepath.Dir(path))
		_ = os.Remove(folder)
		return
	}
	current[k.servers()] = servers
	raw, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return
	}
	_ = writePrivate(filepath.Dir(path), path, raw)
}

func sweepTabFolders(dataDir string) {
	for _, k := range fileKinds {
		folders, _ := filepath.Glob(filepath.Join(dataDir, tabsDir, k.name, "*"))
		for _, f := range folders {
			_, servers, err := tabServers(k, k.file(f))
			if err != nil {
				continue
			}
			entry, _ := servers[TabServer].(map[string]any)
			headers, _ := entry["headers"].(map[string]any)
			if bearer, _ := headers["Authorization"].(string); strings.HasPrefix(bearer, "Bearer ") {
				tabForget(k, f, strings.TrimPrefix(bearer, "Bearer "))
			}
		}
	}
}
