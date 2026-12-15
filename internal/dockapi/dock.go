package dockapi

import (
	"errors"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/agentlookup"
	"github.com/nodemode-dev/formsocial/internal/agentrun"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type wrap func(httpx.Func) http.Handler

func refusal(err error) (string, string) {
	var f *httpx.Failure
	if errors.As(err, &f) {
		return f.Code, f.Message
	}
	return "refused", err.Error()
}

func (s *Service) kinds(r *http.Request) ([]string, string, string, string) {
	if err := s.run.ChatGate(r); err != nil {
		code, reason := refusal(err)
		return []string{}, "", code, reason
	}
	_, offErr := s.run.AssistantStatus(r.Context())
	if err := s.run.Gate(r); err != nil {
		code, reason := refusal(err)
		chat := "ollama"
		if offErr == nil || agentrun.Android() {
			chat = "assistant"
		}
		return []string{"chat"}, chat, code, reason
	}
	status := s.run.AgentStatus(false)
	chat := "claude"
	switch {
	case offErr == nil:
		chat = "assistant"
	case !status["claude"].Installed && status["ollama"].Installed:
		chat = "ollama"
	}
	return append(append([]string{}, agentrun.Kinds...), "chat"), chat, "", ""
}

func (s *Service) mountDock(r *httpx.Router, need, owner wrap) {
	r.Handle("GET "+contract.RouteDock, need(func(w http.ResponseWriter, req *http.Request) error {
		kinds, chat, code, reason := s.kinds(req)
		httpx.JSON(w, http.StatusOK, map[string]any{"contract": agentrun.DockContract, "kinds": kinds, "chat": chat, "code": code, "reason": reason, "consent": "credential"})
		return nil
	}))
	r.Handle("GET "+contract.RouteDock+"/agents", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		out := map[string]any{"contract": agentrun.DockContract}
		for kind, info := range s.run.AgentStatus(req.URL.Query().Get("fresh") == "1") {
			out[kind] = info
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}))
	r.Handle("GET "+contract.RouteAgents+"/programs", owner(func(w http.ResponseWriter, req *http.Request) error {
		status := s.run.AgentStatus(req.URL.Query().Get("fresh") == "1")
		list := []map[string]any{}
		for _, kind := range agentlookup.Order {
			info := status[kind]
			list = append(list, map[string]any{"id": kind, "title": info.Title, "installed": info.Installed, "version": info.Version, "finding": info.Finding,
				"said": info.Said, "install": info.Install, "signedIn": info.SignedIn})
		}
		allowed, code, reason := true, "", ""
		if err := s.run.Gate(req); err != nil {
			allowed = false
			code, reason = refusal(err)
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"programs": list, "terminals": map[string]any{"allowed": allowed, "code": code, "reason": reason}})
		return nil
	}))
	r.Handle("GET /api/claude", need(func(w http.ResponseWriter, req *http.Request) error {
		err := s.run.Gate(req)
		out := map[string]any{"enabled": err == nil, "contract": agentrun.DockContract, "engine_url": s.run.EngineURL()}
		if err != nil {
			out["code"], out["reason"] = refusal(err)
		} else {
			out["claude"] = s.run.ClaudeStatus(req.URL.Query().Get("fresh") == "1")
			out["terminal"] = nil
			if running := s.run.Terms.RunningClaude(principal(req).UserID); running != nil {
				out["terminal"] = running.Snapshot()
			}
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	}))
}
