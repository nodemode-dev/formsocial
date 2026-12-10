package dockapi

import (
	"net/http"
	"strings"

	"github.com/coder/websocket"
	"github.com/nodemode-dev/formsocial/internal/agentrun"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const routeTerminal = "/api/terminal"

func (s *Service) terminalOf(r *http.Request) (*agentrun.Session, error) {
	sess := s.run.Terms.Get(principal(r).UserID, r.PathValue("id"))
	if sess == nil {
		return nil, httpx.Fail(http.StatusNotFound, "not_found", "That terminal is closed. Open a new one.")
	}
	return sess, nil
}

func (s *Service) mountTerminals(r *httpx.Router, need wrap) {
	r.Handle("GET "+routeTerminal, need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"terminals": s.run.Terms.List(principal(req).UserID)})
		return nil
	}))
	r.Handle("POST "+routeTerminal, need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		var in struct {
			Kind   string `json:"kind"`
			Cols   int    `json:"cols"`
			Rows   int    `json:"rows"`
			Resume string `json:"resume"`
			Prompt string `json:"prompt"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		sess, err := s.run.Open(req.Context(), principal(req).UserID, in.Kind, strings.TrimSpace(in.Prompt), strings.TrimSpace(in.Resume), in.Cols, in.Rows)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, sess.Snapshot())
		return nil
	}))
	r.Handle("POST "+contract.RouteAgents+"/install", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		var in struct {
			Kind string `json:"kind"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		sess, err := s.run.Install(principal(req).UserID, strings.TrimSpace(in.Kind), in.Cols, in.Rows)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, sess.Snapshot())
		return nil
	}))
	r.Handle("POST /api/claude/open", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		var in struct {
			Prompt string `json:"prompt"`
			Fresh  bool   `json:"fresh"`
			Resume string `json:"resume"`
			Tab    string `json:"tab"`
			Cols   int    `json:"cols"`
			Rows   int    `json:"rows"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		sess, made, err := s.run.ClaudeOpen(req.Context(), principal(req).UserID, in.Prompt, in.Tab, in.Fresh, strings.TrimSpace(in.Resume), in.Cols, in.Rows)
		if err != nil {
			return err
		}
		status := http.StatusOK
		if made {
			status = http.StatusCreated
		}
		httpx.JSON(w, status, sess.Snapshot())
		return nil
	}))
	r.Handle("POST "+routeTerminal+"/{id}/restart", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		sess, err := s.run.Terms.Restart(principal(req).UserID, req.PathValue("id"))
		if err != nil {
			return httpx.Fail(http.StatusNotFound, "not_found", "That terminal is closed. Open a new one.")
		}
		httpx.JSON(w, http.StatusOK, sess.Snapshot())
		return nil
	}))
	r.Handle("DELETE "+routeTerminal+"/{id}", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"closed": s.run.Terms.Close(principal(req).UserID, req.PathValue("id"))})
		return nil
	}))
	r.Handle("GET "+routeTerminal+"/{id}/attach", need(func(w http.ResponseWriter, req *http.Request) error {
		if err := s.run.Gate(req); err != nil {
			return err
		}
		sess, err := s.terminalOf(req)
		if err != nil {
			return err
		}
		c, err := websocket.Accept(w, req, nil)
		if err != nil {
			return nil
		}
		agentrun.Attach(req.Context(), c, sess)
		return nil
	}))
}
