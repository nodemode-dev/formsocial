package agentrun

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const maxRounds = 12

const keepHistory = 80

type ollamaCall struct {
	Function struct {
		Index     *int            `json:"index,omitempty"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type ollamaMessage struct {
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	Thinking  string       `json:"thinking,omitempty"`
	ToolCalls []ollamaCall `json:"tool_calls,omitempty"`
	ToolName  string       `json:"tool_name,omitempty"`
}

type ollamaChunk struct {
	Message    ollamaMessage `json:"message"`
	Done       bool          `json:"done"`
	PromptEval int           `json:"prompt_eval_count"`
	Eval       int           `json:"eval_count"`
	Error      string        `json:"error"`
}

type hooks struct {
	text     func(string)
	tool     func(id, name, input string)
	toolDone func(id string, failed bool)
}

type tally struct {
	rounds, input, output, context int
}

var errTooManyRounds = errors.New("the model kept calling tools for 12 rounds, so FormSocial stopped it; ask again with a narrower request")

func (s *Service) ollamaModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.OllamaURL()+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	names := []string{}
	for _, m := range out.Models {
		if n := firstOf(m.Name, m.Model); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Service) OllamaModels(ctx context.Context) ([]string, string, error) {
	names, err := s.ollamaModels(ctx)
	if err != nil {
		return []string{}, "", httpx.Fail(http.StatusBadGateway, "ollama_missing", "Ollama did not answer at "+s.OllamaURL()+". Start it on the computer FormSocial runs on with: ollama serve")
	}
	chosen, _ := s.pickModel(ctx, "", names)
	return names, chosen, nil
}

func (s *Service) pickModel(ctx context.Context, asked string, names []string) (string, error) {
	if m := strings.TrimSpace(asked); m != "" {
		return m, nil
	}
	if s.d.Services != nil && s.d.Services.Settings != nil {
		if v, err := s.d.Services.Settings.Get(ctx, SettingOllamaModel); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), nil
		}
	}
	if names == nil {
		var err error
		if names, err = s.ollamaModels(ctx); err != nil {
			return "", httpx.Fail(http.StatusBadGateway, "ollama_missing", "Ollama did not answer at "+s.OllamaURL()+". Start it on the computer FormSocial runs on with: ollama serve")
		}
	}
	if len(names) == 0 {
		return "", httpx.Fail(http.StatusBadRequest, "no_model", "Ollama has no models yet. Add a model to Ollama on the computer it runs on, then try again.")
	}
	return names[0], nil
}

func toolSpecs(list []mcpTool) []map[string]any {
	out := []map[string]any{}
	for _, t := range list {
		params := t.InputSchema
		if len(params) == 0 || string(params) == "null" {
			params = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": params}})
	}
	return out
}

func (s *Service) ollamaRound(ctx context.Context, model string, history []ollamaMessage, tools []map[string]any, h hooks, t *tally) (ollamaMessage, error) {
	body := map[string]any{"model": model, "messages": history, "stream": true}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return ollamaMessage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.OllamaURL()+"/api/chat", bytes.NewReader(raw))
	if err != nil {
		return ollamaMessage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return ollamaMessage{}, fmt.Errorf("Ollama did not answer at %s", s.OllamaURL())
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e)
		return ollamaMessage{}, fmt.Errorf("Ollama refused the request: %s", firstOf(e.Error, res.Status))
	}
	reply := ollamaMessage{Role: "assistant"}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var c ollamaChunk
		if json.Unmarshal(sc.Bytes(), &c) != nil {
			continue
		}
		if c.Error != "" {
			return reply, fmt.Errorf("Ollama stopped: %s", c.Error)
		}
		if c.Message.Content != "" {
			reply.Content += c.Message.Content
			h.text(c.Message.Content)
		}
		reply.Thinking += c.Message.Thinking
		reply.ToolCalls = append(reply.ToolCalls, c.Message.ToolCalls...)
		if c.Done {
			t.input += c.PromptEval
			t.output += c.Eval
			if c.PromptEval > 0 {
				t.context = c.PromptEval + c.Eval
			}
			break
		}
	}
	if err := sc.Err(); err != nil {
		return reply, err
	}
	return reply, ctx.Err()
}

func (s *Service) ollamaLoop(ctx context.Context, model string, history []ollamaMessage, mcp *mcpClient, tools []map[string]any, h hooks) ([]ollamaMessage, tally, error) {
	var t tally
	seq := 0
	for t.rounds < maxRounds {
		t.rounds++
		reply, err := s.ollamaRound(ctx, model, history, tools, h, &t)
		if err != nil {
			return history, t, err
		}
		history = append(history, reply)
		if len(reply.ToolCalls) == 0 {
			return history, t, nil
		}
		for _, call := range reply.ToolCalls {
			seq++
			id := fmt.Sprintf("o%d-%d", t.rounds, seq)
			name := call.Function.Name
			h.tool(id, name, brief(json.RawMessage(call.Function.Arguments)))
			text, failed := mcp.run(ctx, name, call.Function.Arguments)
			if ctx.Err() != nil {
				return history, t, ctx.Err()
			}
			h.toolDone(id, failed)
			history = append(history, ollamaMessage{Role: "tool", ToolName: name, Content: text})
		}
	}
	return history, t, errTooManyRounds
}

func trimHistory(h []ollamaMessage) []ollamaMessage {
	if len(h) <= keepHistory+1 {
		return h
	}
	return append([]ollamaMessage{h[0]}, h[len(h)-keepHistory:]...)
}
