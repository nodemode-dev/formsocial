package agentrun

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const ollamaNote = chatNote + " You run on a local Ollama model: call one tool at a time, and when a tool answers with an error, say so plainly instead of guessing."

func (s *Service) mcpFor(token string) *mcpClient {
	return &mcpClient{http: s.client, url: s.EngineURL() + "/mcp", token: token}
}

func (s *Service) StartOllama(ctx context.Context, userID, shown, prompt, model, note string) (func(Emit), error) {
	ch := s.Ollama.Of(userID)
	if ch.Busy() {
		return nil, busyFail
	}
	if st := s.OllamaStatus(ctx, true); !st.Installed {
		return nil, httpx.Fail(http.StatusBadRequest, "ollama_missing", st.Said)
	}
	chosen, err := s.pickModel(ctx, model, nil)
	if err != nil {
		return nil, err
	}
	token, revoke, err := s.tabToken(ctx, userID, "Ollama chat in FormSocial")
	if err != nil {
		return nil, err
	}
	if _, ok := ch.begin(shown, note); !ok {
		revoke()
		return nil, busyFail
	}
	return func(send Emit) {
		defer revoke()
		send("start", map[string]any{"text": shown, "note": note})
		ch.runOllama(s, chosen, prompt, s.mcpFor(token), send)
	}, nil
}

func (c *Chat) runOllama(s *Service, model, prompt string, mcp *mcpClient, send Emit) {
	started := time.Now()
	reply := Message{Role: "assistant", Parts: []Part{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.setStop(cancel)
	c.mu.Lock()
	c.state.Usage.Model = model
	c.state.Session = ""
	history := append([]ollamaMessage{}, c.history...)
	c.mu.Unlock()
	if len(history) == 0 {
		history = []ollamaMessage{{Role: "system", Content: ollamaNote}}
	}
	history = append(history, ollamaMessage{Role: "user", Content: prompt})
	list, err := mcp.tools(ctx)
	if err != nil {
		send("notice", map[string]any{"text": "FormSocial's tools could not be listed, so the model answers without them: " + err.Error()})
	}
	h := hooks{
		text: func(t string) {
			reply.addText(t)
			c.setLive(&reply)
			send("delta", map[string]any{"text": t})
		},
		tool: func(id, name, input string) {
			reply.Parts = append(reply.Parts, Part{Kind: "tool", ID: id, Name: name, Input: input, Status: "running"})
			c.setLive(&reply)
			send("tool", map[string]any{"id": id, "name": name, "input": input})
		},
		toolDone: func(id string, failed bool) {
			status := "done"
			if failed {
				status = "error"
			}
			reply.setTool(id, status)
			c.setLive(&reply)
			send("toolDone", map[string]any{"id": id, "status": status})
		},
	}
	history, t, err := s.ollamaLoop(ctx, model, history, mcp, toolSpecs(list), h)
	switch {
	case err != nil && (c.wasCancelled() || errors.Is(err, context.Canceled)):
		reply.Error = "Stopped"
	case err != nil:
		reply.Error = err.Error()
	}
	c.mu.Lock()
	if err == nil {
		c.history = trimHistory(history)
	}
	c.state.Usage.Input += t.input
	c.state.Usage.Output += t.output
	if t.context > 0 {
		c.state.Usage.Context = t.context
	}
	c.mu.Unlock()
	rounds := t.rounds
	c.finish(reply, started, &Meta{Turns: &rounds, InputTokens: t.input, OutputTokens: t.output}, send)
}
