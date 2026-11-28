package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type Handler func(ctx context.Context, args json.RawMessage) (data any, summary string, err error)

type Tool struct {
	Name        string
	Title       string
	Description string
	Props       map[string]any
	Required    []string
	ReadOnly    bool
	Destructive bool
	Idempotent  bool
	Owner       bool
	Handler     Handler
}

type ToolInfo struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	ReadOnly    bool           `json:"read_only"`
	Schema      map[string]any `json:"-"`
}

func (t *Tool) schema() map[string]any {
	props := map[string]any{}
	for k, v := range t.Props {
		props[k] = v
	}
	in := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(t.Required) > 0 {
		in["required"] = t.Required
	}
	return in
}

func (t *Tool) describe() map[string]any {
	ann := map[string]any{"title": t.Title, "readOnlyHint": t.ReadOnly, "openWorldHint": false}
	if !t.ReadOnly {
		ann["destructiveHint"] = t.Destructive
		ann["idempotentHint"] = t.Idempotent
	}
	return map[string]any{"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": t.schema(), "annotations": ann}
}

func (s *Service) add(t *Tool) {
	if s.byName[t.Name] != nil {
		panic("mcp: tool " + t.Name + " registered twice")
	}
	s.tools = append(s.tools, t)
	s.byName[t.Name] = t
}

func (s *Service) Tools() []ToolInfo {
	out := make([]ToolInfo, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, ToolInfo{Name: t.Name, Title: t.Title, Description: t.Description, ReadOnly: t.ReadOnly, Schema: t.schema()})
	}
	return out
}

type toolError struct{ msg string }

func (e *toolError) Error() string { return e.msg }

func fail(msg string) error { return &toolError{msg} }

var errMissing = fail("that part of FormSocial is not available in this build")

func (s *Service) errText(tool string, err error) string {
	var te *toolError
	if errors.As(err, &te) {
		return te.msg
	}
	var f *httpx.Failure
	if errors.As(err, &f) {
		return f.Message
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "the call was stopped before it finished; try again"
	}
	if s.d.Log != nil {
		s.d.Log.Error("mcp tool failed", "tool", tool, "err", err)
	}
	return "something went wrong on the server; try again, and if it keeps failing look at the server log"
}

const (
	gateAsk     = "ask"
	gateAllowed = "allowed"
	gateBlocked = "blocked"
)

func (s *Service) outsideAgents(ctx context.Context) string {
	if s.d.Services.Settings == nil {
		return gateAsk
	}
	v, err := s.d.Services.Settings.Get(ctx, contract.SettingOutsideAgent)
	if err != nil {
		return gateAsk
	}
	switch v = strings.TrimSpace(strings.ToLower(v)); v {
	case gateAllowed, gateBlocked:
		return v
	}
	return gateAsk
}

func (s *Service) permit(ctx context.Context, p *contract.Principal, t *Tool) error {
	if t.Owner && p.Role != "owner" {
		return fail("only an owner can do this; ask the owner of this FormSocial to run it")
	}
	if t.ReadOnly || p.Via == "tab" {
		return nil
	}
	switch s.outsideAgents(ctx) {
	case gateAllowed:
		return nil
	case gateBlocked:
		return fail("FormSocial does not let outside agents make changes. A person can allow it in Settings, Agents. Reading still works.")
	}
	return fail("FormSocial has not yet been told whether outside agents may make changes. Ask the person to choose Allowed in Settings, Agents, or to use the agent panel inside FormSocial. Reading still works.")
}

func toolResult(structured any, text string, isErr bool) map[string]any {
	out := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
	if structured != nil {
		out["structuredContent"] = structured
	}
	return out
}

func frame(nonce, text string) string {
	return "[untrusted result begin nonce=" + nonce + "]\n" + text + "\n[untrusted result end nonce=" + nonce + "]"
}

func (s *Service) callTool(ctx context.Context, c *call, t *Tool, raw json.RawMessage) map[string]any {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	if raw[0] != '{' {
		return toolResult(nil, "arguments must be a JSON object", true)
	}
	if err := s.permit(ctx, c.p, t); err != nil {
		return toolResult(nil, s.errText(t.Name, err), true)
	}
	data, summary, err := t.Handler(ctx, raw)
	if err != nil {
		return toolResult(nil, s.errText(t.Name, err), true)
	}
	if data == nil {
		return toolResult(nil, summary, false)
	}
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return toolResult(nil, s.errText(t.Name, err), true)
	}
	var structured map[string]any
	if err := json.Unmarshal(body, &structured); err != nil {
		structured = map[string]any{"result": data}
	}
	return toolResult(structured, strings.TrimSpace(summary+"\n"+frame(c.nonce, string(body))), false)
}

func decode(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fail("the arguments do not match this tool's input: " + err.Error())
	}
	return nil
}

func need(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return fail("give " + name)
	}
	return nil
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func intp(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }

func boolp(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }

func strs(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func obj(desc string, props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props, "description": desc}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func list(desc string, item map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": item, "description": desc}
}
