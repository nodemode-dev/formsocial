package agentkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
)

func entryFor(program string, o InstallOptions) map[string]any {
	switch program {
	case "claude":
		return map[string]any{
			"type":    "http",
			"url":     "${" + URLVar + ":-" + o.URL + "}/mcp",
			"headers": map[string]any{"Authorization": "Bearer ${" + TokenVar + "}"},
		}
	case "cursor":
		return map[string]any{
			"url":     o.URL + "/mcp",
			"headers": map[string]any{"Authorization": "Bearer ${env:" + TokenVar + "}"},
		}
	}
	env := map[string]any{URLVar: o.URL}
	if o.Token != "" {
		env[TokenVar] = o.Token
	}
	return map[string]any{"command": o.Binary, "args": []any{"mcp"}, "env": env}
}

func sameJSON(raw json.RawMessage, want map[string]any) bool {
	var have any
	if err := json.Unmarshal(raw, &have); err != nil {
		return false
	}
	b, err := json.Marshal(want)
	if err != nil {
		return false
	}
	var w any
	if err := json.Unmarshal(b, &w); err != nil {
		return false
	}
	return reflect.DeepEqual(have, w)
}

func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mergeJSON(before []byte, entry map[string]any, replace bool) ([]byte, string, error) {
	top := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(before)) > 0 {
		if err := json.Unmarshal(before, &top); err != nil {
			return nil, "", errors.New("the file is not valid JSON, so it was left alone")
		}
	}
	servers := map[string]json.RawMessage{}
	if raw, ok := top["mcpServers"]; ok && string(bytes.TrimSpace(raw)) != "null" {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return nil, "", errors.New("mcpServers in the file is not an object, so it was left alone")
		}
	}
	status := StatusAdded
	if cur, ok := servers[Server]; ok {
		if sameJSON(cur, entry) {
			return before, StatusUnchanged, nil
		}
		if !replace {
			return before, StatusTaken, nil
		}
		status = StatusReplaced
	}
	raw, err := encode(entry)
	if err != nil {
		return nil, "", err
	}
	servers[Server] = json.RawMessage(bytes.TrimSpace(raw))
	sraw, err := encode(servers)
	if err != nil {
		return nil, "", err
	}
	top["mcpServers"] = json.RawMessage(bytes.TrimSpace(sraw))
	out, err := encode(top)
	if err != nil {
		return nil, "", err
	}
	return out, status, nil
}

func readIfExists(path string) ([]byte, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}
