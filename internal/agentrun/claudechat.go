package agentrun

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const chatNote = Note + " You are answering in FormSocial's chat, shown as plain text in a panel: write short paragraphs, " +
	"use a list when you changed several things, name the posts you touched by title, and keep tool calls few."

var hiddenTools = map[string]bool{"ToolSearch": true}

var busyFail = httpx.Fail(http.StatusConflict, "busy", "The chat is still answering. Wait for it, or press Stop.")

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func usageOf(u map[string]any) (int, int) {
	return num(u["input_tokens"]) + num(u["cache_creation_input_tokens"]) + num(u["cache_read_input_tokens"]), num(u["output_tokens"])
}

func chatArgv(path, session, mcp string) ([]string, error) {
	argv := []string{path, "-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--mcp-config", mcp, "--allowedTools", ToolPrefix, "--append-system-prompt", chatNote}
	if session != "" {
		argv = append(argv, "--resume", session)
	}
	return launch(argv)
}

func (s *Service) StartClaude(ctx context.Context, userID, shown, prompt, note string) (func(Emit), error) {
	ch := s.Claude.Of(userID)
	if ch.Busy() {
		return nil, busyFail
	}
	found := s.findProgram("claude")
	if found.State != "runs" {
		return nil, httpx.Fail(http.StatusBadRequest, "claude_missing", said(found))
	}
	cwd, err := s.workFolder(userID)
	if err != nil {
		return nil, err
	}
	token, revoke, err := s.tabToken(ctx, userID, "Claude Code chat in FormSocial")
	if err != nil {
		return nil, err
	}
	cfg, err := tabConfigFile(s.d.Config.DataDir, store.NewID(), s.EngineURL(), token)
	if err != nil {
		revoke()
		return nil, err
	}
	session, ok := ch.begin(shown, note)
	if !ok {
		revoke()
		_ = os.Remove(cfg)
		return nil, busyFail
	}
	env := s.childEnv(found.Path, TokenVar+"="+token)
	return func(send Emit) {
		defer revoke()
		defer os.Remove(cfg)
		send("start", map[string]any{"text": shown, "note": note})
		argv, err := chatArgv(found.Path, session, cfg)
		if err != nil {
			ch.finish(Message{Role: "assistant", Parts: []Part{}, Error: "Claude Code could not run: " + err.Error()}, time.Now(), &Meta{}, send)
			return
		}
		ch.runClaude(argv, prompt, cwd, env, send)
	}, nil
}

func (c *Chat) runClaude(argv []string, text, dir string, env []string, send Emit) {
	reply := Message{Role: "assistant", Parts: []Part{}}
	started := time.Now()
	var tail []string
	var tailMu sync.Mutex
	var result map[string]any
	doneOut, callOut := 0, 0
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdin = strings.NewReader(text)
	stdout, err := cmd.StdoutPipe()
	var stderr *bufio.Scanner
	if err == nil {
		se, perr := cmd.StderrPipe()
		err = perr
		if err == nil {
			stderr = bufio.NewScanner(se)
		}
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		reply.Error = "Claude Code could not run: " + err.Error()
		c.finish(reply, started, &Meta{}, send)
		return
	}
	c.setStop(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		p := cmd.Process
		go func() {
			time.Sleep(3 * time.Second)
			_ = p.Kill()
		}()
	})
	go func() {
		for stderr.Scan() {
			tailMu.Lock()
			tail = append(tail, stderr.Text())
			if len(tail) > 15 {
				tail = tail[len(tail)-15:]
			}
			tailMu.Unlock()
		}
	}()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var ev map[string]any
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev["parent_tool_use_id"] != nil {
			continue
		}
		switch ev["type"] {
		case "system":
			if ev["subtype"] == "init" {
				c.mu.Lock()
				if v, _ := ev["session_id"].(string); v != "" {
					c.state.Session = v
				}
				if m, _ := ev["model"].(string); m != "" {
					c.state.Usage.Model = m
				}
				c.mu.Unlock()
			}
		case "stream_event":
			e, _ := ev["event"].(map[string]any)
			d, _ := e["delta"].(map[string]any)
			switch e["type"] {
			case "message_start", "message_delta":
				var u map[string]any
				if e["type"] == "message_start" {
					msg, _ := e["message"].(map[string]any)
					u, _ = msg["usage"].(map[string]any)
				} else {
					u, _ = e["usage"].(map[string]any)
				}
				if u == nil {
					break
				}
				used, out := usageOf(u)
				c.mu.Lock()
				if e["type"] == "message_start" {
					doneOut += callOut
					callOut = 0
					if used > 0 {
						c.state.Usage.Context = used
					}
				} else {
					callOut = out
				}
				us := c.state.Usage
				c.mu.Unlock()
				send("usage", map[string]any{"context": us.Context, "window": us.Window, "output": doneOut + callOut, "model": us.Model})
			case "content_block_delta":
				if d["type"] == "text_delta" {
					if t, _ := d["text"].(string); t != "" {
						reply.addText(t)
						c.setLive(&reply)
						send("delta", map[string]any{"text": t})
					}
				}
			}
		case "assistant":
			msg, _ := ev["message"].(map[string]any)
			blocks, _ := msg["content"].([]any)
			for _, raw := range blocks {
				b, _ := raw.(map[string]any)
				name, _ := b["name"].(string)
				if b["type"] != "tool_use" || hiddenTools[name] {
					continue
				}
				id, _ := b["id"].(string)
				p := Part{Kind: "tool", ID: id, Name: toolName(name), Input: brief(b["input"]), Status: "running"}
				reply.Parts = append(reply.Parts, p)
				c.setLive(&reply)
				send("tool", map[string]any{"id": p.ID, "name": p.Name, "input": p.Input})
			}
		case "user":
			msg, _ := ev["message"].(map[string]any)
			blocks, _ := msg["content"].([]any)
			for _, raw := range blocks {
				b, _ := raw.(map[string]any)
				if b["type"] != "tool_result" {
					continue
				}
				id, _ := b["tool_use_id"].(string)
				status := "done"
				if isErr, _ := b["is_error"].(bool); isErr {
					status = "error"
				}
				if reply.setTool(id, status) {
					c.setLive(&reply)
					send("toolDone", map[string]any{"id": id, "status": status})
				}
			}
		case "result":
			result = ev
			total, _ := ev["usage"].(map[string]any)
			in, out := usageOf(total)
			c.mu.Lock()
			if v, _ := ev["session_id"].(string); v != "" {
				c.state.Session = v
			}
			c.state.Usage.Input += in
			c.state.Usage.Output += out
			if cost, ok := ev["total_cost_usd"].(float64); ok {
				c.state.Usage.CostUSD += cost
			}
			if mu, ok := ev["modelUsage"].(map[string]any); ok {
				if per, ok := mu[c.state.Usage.Model].(map[string]any); ok {
					if w := num(per["contextWindow"]); w > 0 {
						c.state.Usage.Window = w
					}
				}
			}
			c.mu.Unlock()
		}
	}
	_ = cmd.Wait()
	tailMu.Lock()
	last := ""
	if len(tail) > 0 {
		last = tail[len(tail)-1]
	}
	tailMu.Unlock()
	switch {
	case result == nil && c.wasCancelled():
		reply.Error = "Stopped"
	case result == nil:
		reply.Error = "Claude Code stopped before answering"
		if last != "" {
			reply.Error += ": " + last
		}
	case result["is_error"] == true:
		if r, _ := result["result"].(string); r != "" {
			reply.Error = r
		} else {
			reply.Error = "Claude Code reported an error"
		}
	}
	meta := &Meta{}
	if result != nil {
		if t, ok := result["num_turns"].(float64); ok {
			n := int(t)
			meta.Turns = &n
		}
		if cost, ok := result["total_cost_usd"].(float64); ok {
			meta.CostUSD = &cost
		}
		u, _ := result["usage"].(map[string]any)
		meta.InputTokens, meta.OutputTokens = usageOf(u)
	}
	c.finish(reply, started, meta, send)
}
