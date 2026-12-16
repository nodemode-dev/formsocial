package dockapi

import (
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/agentrun"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	routeClaudeChat    = "/api/claude/chat"
	routeOllama        = contract.RouteAgents + "/ollama"
	routeOllamaChat    = routeOllama + "/chat"
	routeAssistant     = contract.RouteAgents + "/assistant"
	routeAssistantChat = routeAssistant + "/chat"
)

type chatKind struct {
	base  string
	gate  func(*http.Request) error
	chats *agentrun.Chats
	start func(r *http.Request, in chatInput, shown, prompt string) (func(agentrun.Emit), error)
	model bool
}

func (s *Service) mountChats(r *httpx.Router, need wrap) {
	claude := chatKind{base: routeClaudeChat, gate: s.run.Gate, chats: s.run.Claude,
		start: func(req *http.Request, in chatInput, shown, prompt string) (func(agentrun.Emit), error) {
			return s.run.StartClaude(req.Context(), principal(req).UserID, shown, prompt, strings.TrimSpace(in.Note))
		}}
	ollama := chatKind{base: routeOllamaChat, gate: s.run.ChatGate, chats: s.run.Ollama, model: true,
		start: func(req *http.Request, in chatInput, shown, prompt string) (func(agentrun.Emit), error) {
			return s.run.StartOllama(req.Context(), principal(req).UserID, shown, prompt, in.Model, strings.TrimSpace(in.Note))
		}}
	assistant := chatKind{base: routeAssistantChat, gate: s.run.ChatGate, chats: s.run.Assistant,
		start: func(req *http.Request, in chatInput, shown, prompt string) (func(agentrun.Emit), error) {
			return s.run.StartAssistant(req.Context(), principal(req).UserID, shown, prompt, strings.TrimSpace(in.Note))
		}}
	for _, k := range []chatKind{claude, ollama, assistant} {
		s.mountChat(r, need, k)
	}
	r.Handle("GET "+routeAssistant+"/status", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.ChatGate(req); err != nil {
			return err
		}
		e, err := s.run.AssistantStatus(req.Context())
		out := map[string]any{"ready": err == nil, "provider": e.Name, "model": e.Model, "said": ""}
		if err != nil {
			out["said"] = err.Error()
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}))
	r.Handle("GET "+routeOllama+"/status", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.ChatGate(req); err != nil {
			return err
		}
		st := s.run.OllamaStatus(req.Context(), req.URL.Query().Get("fresh") == "1")
		out := map[string]any{"installed": st.Installed, "version": st.Version, "said": st.Said, "install": st.Install, "models": []string{}, "model": ""}
		if st.Installed {
			models, model, err := s.run.OllamaModels(req.Context())
			if err == nil {
				out["models"], out["model"] = models, model
			}
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}))
}

func (s *Service) mountChat(r *httpx.Router, need wrap, k chatKind) {
	r.Handle("GET "+k.base, need(func(w http.ResponseWriter, req *http.Request) error {
		if err := k.gate(req); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, k.chats.Of(principal(req).UserID).Snapshot())
		return nil
	}))
	r.Handle("POST "+k.base, need(func(w http.ResponseWriter, req *http.Request) error {
		if err := k.gate(req); err != nil {
			return err
		}
		var in chatInput
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if !k.model && in.Model != "" {
			return httpx.Fail(http.StatusBadRequest, "bad_json", "Claude Code picks its own model here, so leave model out.")
		}
		shown, prompt, err := in.prompt()
		if err != nil {
			return err
		}
		run, err := k.start(req, in, shown, prompt)
		if err != nil {
			return err
		}
		stream(w, req, k.chats.Of(principal(req).UserID), run)
		return nil
	}))
	r.Handle("POST "+k.base+"/cancel", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := k.gate(req); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"stopped": k.chats.Of(principal(req).UserID).Cancel()})
		return nil
	}))
	r.Handle("POST "+k.base+"/reset", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := k.gate(req); err != nil {
			return err
		}
		k.chats.Of(principal(req).UserID).Reset()
		httpx.JSON(w, http.StatusOK, map[string]any{"reset": true})
		return nil
	}))
	r.Handle("GET "+k.base+"/events", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := k.gate(req); err != nil {
			return err
		}
		return follow(w, req, k.chats.Of(principal(req).UserID))
	}))
}
