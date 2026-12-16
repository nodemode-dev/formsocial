package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/providers"
)

const assistantNote = chatNote + " You run on a language model provider the person chose: call one tool at a time, and when a tool answers with an error, say so plainly instead of guessing."

func assistantTools(list []mcpTool) []providers.Tool {
	out := make([]providers.Tool, 0, len(list))
	for _, t := range list {
		out = append(out, providers.Tool{Name: t.Name, Description: t.Description, Parameters: t.InputSchema})
	}
	return out
}

func (s *Service) AssistantStatus(ctx context.Context) (providers.Entry, error) {
	if s.Providers == nil {
		return providers.Entry{}, errors.New("The assistant is not available in this FormSocial.")
	}
	return s.Providers.Ready(ctx)
}

func (s *Service) StartAssistant(ctx context.Context, userID, shown, prompt, note string) (func(Emit), error) {
	ch := s.Assistant.Of(userID)
	if ch.Busy() {
		return nil, busyFail
	}
	e, err := s.AssistantStatus(ctx)
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, "assistant_off", err.Error())
	}
	token, revoke, err := s.tabToken(ctx, userID, "Assistant chat in FormSocial")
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
		ch.runAssistant(s, e, prompt, s.mcpFor(token), send)
	}, nil
}

func (c *Chat) runAssistant(s *Service, e providers.Entry, prompt string, mcp *mcpClient, send Emit) {
	started := time.Now()
	reply := Message{Role: "assistant", Parts: []Part{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.setStop(cancel)
	c.mu.Lock()
	c.state.Usage.Model = e.Name + " · " + e.Model
	c.state.Session = ""
	history := append([]providers.Message{}, c.turns...)
	c.mu.Unlock()
	history = append(history, providers.Message{Role: "user", Content: prompt})
	list, err := mcp.tools(ctx)
	if err != nil {
		send("notice", map[string]any{"text": "FormSocial's tools could not be listed, so the model answers without them: " + err.Error()})
	}
	tools := assistantTools(list)
	var t tally
	seq := 0
	err = errTooManyRounds
	for t.rounds < maxRounds {
		t.rounds++
		got, turnErr := s.Providers.Turn(ctx, e, assistantNote, history, tools)
		if turnErr != nil {
			err = turnErr
			break
		}
		t.input += got.Input
		t.output += got.Output
		if got.Text != "" {
			reply.addText(got.Text)
			c.setLive(&reply)
			send("delta", map[string]any{"text": got.Text})
		}
		ids := make([]string, len(got.ToolCalls))
		for i := range got.ToolCalls {
			seq++
			ids[i] = fmt.Sprintf("a%d-%d", t.rounds, seq)
			if got.ToolCalls[i].ID == "" {
				got.ToolCalls[i].ID = ids[i]
			}
		}
		history = append(history, providers.Message{Role: "assistant", Content: got.Text, ToolCalls: got.ToolCalls})
		if len(got.ToolCalls) == 0 {
			err = nil
			break
		}
		for i, call := range got.ToolCalls {
			id := ids[i]
			args := json.RawMessage(call.Arguments)
			if !json.Valid(args) {
				args = json.RawMessage("{}")
			}
			reply.Parts = append(reply.Parts, Part{Kind: "tool", ID: id, Name: call.Name, Input: brief(args), Status: "running"})
			c.setLive(&reply)
			send("tool", map[string]any{"id": id, "name": call.Name, "input": brief(args)})
			text, failed := mcp.run(ctx, call.Name, args)
			if ctx.Err() != nil {
				break
			}
			status := "done"
			if failed {
				status = "error"
			}
			reply.setTool(id, status)
			c.setLive(&reply)
			send("toolDone", map[string]any{"id": id, "status": status})
			history = append(history, providers.Message{Role: "tool", ToolCallID: call.ID, Content: text})
		}
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
	}
	switch {
	case err != nil && (c.wasCancelled() || errors.Is(err, context.Canceled)):
		reply.Error = "Stopped"
	case err != nil:
		reply.Error = err.Error()
	}
	c.mu.Lock()
	if err == nil {
		if len(history) > keepHistory {
			history = history[len(history)-keepHistory:]
			for len(history) > 0 && history[0].Role != "user" {
				history = history[1:]
			}
		}
		c.turns = history
	}
	c.state.Usage.Input += t.input
	c.state.Usage.Output += t.output
	c.mu.Unlock()
	rounds := t.rounds
	c.finish(reply, started, &Meta{Turns: &rounds, InputTokens: t.input, OutputTokens: t.output}, send)
}
