package agentrun

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
)

const mcpVersion = "2026-07-28"

const mcpMeta = "io.modelcontextprotocol/"

type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type mcpClient struct {
	http  *http.Client
	url   string
	token string
	seq   int
}

func headerSafe(v string) string {
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(v)) + "?="
		}
	}
	return v
}

func (m *mcpClient) call(ctx context.Context, method, name string, params map[string]any) (json.RawMessage, error) {
	m.seq++
	if params == nil {
		params = map[string]any{}
	}
	params["_meta"] = map[string]any{
		mcpMeta + "protocolVersion": mcpVersion,
		mcpMeta + "clientInfo":      map[string]any{"name": "formsocial-ollama", "version": app.Version},
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.seq, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	h := req.Header
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json, text/event-stream")
	h.Set("Authorization", "Bearer "+m.token)
	h.Set("MCP-Protocol-Version", mcpVersion)
	h.Set("Mcp-Method", method)
	if name != "" {
		h.Set("Mcp-Name", headerSafe(name))
	}
	res, err := m.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("FormSocial's own tools did not answer: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		raw = lastEventData(raw)
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("FormSocial's own tools answered with status %d and no readable reply", res.StatusCode)
	}
	if out.Error != nil {
		return nil, errors.New(out.Error.Message)
	}
	return out.Result, nil
}

func lastEventData(raw []byte) []byte {
	var last []byte
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if rest, ok := bytes.CutPrefix(bytes.TrimRight(line, "\r"), []byte("data:")); ok {
			last = bytes.TrimSpace(rest)
		}
	}
	return last
}

func (m *mcpClient) tools(ctx context.Context) ([]mcpTool, error) {
	raw, err := m.call(ctx, "tools/list", "", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []mcpTool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Tools, nil
}

func (m *mcpClient) run(ctx context.Context, name string, args json.RawMessage) (string, bool) {
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	raw, err := m.call(ctx, "tools/call", name, map[string]any{"name": name, "arguments": args})
	if err != nil {
		return err.Error(), true
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return string(raw), false
	}
	texts := []string{}
	for _, c := range out.Content {
		if c.Type == "text" && c.Text != "" {
			texts = append(texts, c.Text)
		}
	}
	if len(texts) == 0 && len(out.Structured) > 0 {
		texts = append(texts, string(out.Structured))
	}
	return strings.Join(texts, "\n"), out.IsError
}
