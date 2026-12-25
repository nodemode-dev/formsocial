package agentrun

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/agentlookup"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

var Kinds = []string{"shell", "claude", "codex", "opencode", "grok", "cursor", "antigravity", "ollama"}

func launch(argv []string) ([]string, error) { return agentlookup.StartArgv(argv, nil, "") }

func failed(err error) error {
	return httpx.Fail(http.StatusBadRequest, "terminal_failed", "The terminal did not start: "+err.Error()+".")
}

func (s *Service) Open(ctx context.Context, userID, kind, prompt, resume string, cols, rows int) (*Session, error) {
	switch kind {
	case "", "shell":
		return s.openShell(userID, cols, rows)
	case "claude":
		return s.openClaude(ctx, userID, prompt, resume, cols, rows)
	case "codex", "opencode", "cursor", "antigravity", "grok":
		return s.openAgent(ctx, userID, kind, cols, rows)
	case "ollama":
		return s.openOllama(ctx, userID, cols, rows)
	}
	return nil, httpx.Fail(http.StatusBadRequest, "bad_kind", "FormSocial does not know that kind of terminal. Pick shell, claude, codex, opencode, grok, cursor, antigravity or ollama.")
}

func (s *Service) openShell(userID string, cols, rows int) (*Session, error) {
	cwd, err := s.workFolder(userID)
	if err != nil {
		return nil, err
	}
	sess, err := s.Terms.Open(userID, "", "shell", cwd, nil, agentlookup.ShellEnv(s.childEnv("")), cols, rows)
	if err != nil {
		return nil, failed(err)
	}
	return sess, nil
}

func (s *Service) openClaude(ctx context.Context, userID, prompt, resume string, cols, rows int) (*Session, error) {
	extra := []string{}
	title := "Claude Code"
	if resume != "" {
		extra = append(extra, "--resume", resume)
		title = "Claude Code (from Chat)"
		prompt = ""
	}
	found := s.findProgram("claude")
	if found.State != "runs" {
		return nil, httpx.Fail(http.StatusBadRequest, "claude_missing", said(found))
	}
	cwd, err := s.workFolder(userID)
	if err != nil {
		return nil, err
	}
	token, revoke, err := s.tabToken(ctx, userID, "Claude Code tab in FormSocial")
	if err != nil {
		return nil, err
	}
	cfg, err := tabConfigFile(s.d.Config.DataDir, store.NewID(), s.EngineURL(), token)
	if err != nil {
		revoke()
		return nil, err
	}
	argv, later, files, err := s.startClaude(cwd, claudeWords{path: found.Path, cfg: cfg, note: Note, tail: extra, prompt: prompt})
	end := func() {
		revoke()
		_ = os.Remove(cfg)
		forgetFiles(files)
	}
	if err != nil {
		end()
		return nil, failed(err)
	}
	sess, err := s.Terms.Open(userID, title, "claude", cwd, argv, s.childEnv(found.Path, TokenVar+"="+token), cols, rows)
	if err != nil {
		end()
		return nil, failed(err)
	}
	sess.OnClose(end)
	if later != "" {
		sess.typeWhenReady(later, 45*time.Second)
	}
	return sess, nil
}

func (s *Service) openAgent(ctx context.Context, userID, kind string, cols, rows int) (*Session, error) {
	found := s.findProgram(kind)
	if found.State != "runs" {
		return nil, httpx.Fail(http.StatusBadRequest, "agent_missing", said(found))
	}
	cwd, err := s.workFolder(userID)
	if err != nil {
		return nil, err
	}
	title := agentlookup.Programs[kind].Title
	argv := []string{found.Path}
	if kind == "codex" {
		argv = append(argv, codexArgs(s.EngineURL())...)
	}
	if kind == "cursor" && strings.TrimSuffix(strings.ToLower(filepath.Base(found.Path)), ".cmd") == "cursor" {
		argv = append(argv, "agent")
	}
	if kind == "cursor" {
		if _, err := cursorConfig(cwd); err != nil {
			return nil, failed(err)
		}
	}
	token, revoke, err := s.tabToken(ctx, userID, title+" tab in FormSocial")
	if err != nil {
		return nil, err
	}
	end := revoke
	if k, ok := fileKinds[kind]; ok {
		own, err := tabFolder(s.d.Config.DataDir, k, store.NewID())
		if err == nil {
			_, err = tabConfig(k, own, s.EngineURL(), token)
		}
		if err != nil {
			revoke()
			_ = os.RemoveAll(own)
			return nil, failed(err)
		}
		cwd = own
		end = func() {
			revoke()
			tabForget(k, own, token)
		}
	}
	started, err := launch(argv)
	if kind == "codex" && agentlookup.Refused(err) {
		started, err = launch(append([]string{found.Path}, codexBareArgs(s.EngineURL())...))
	}
	if err != nil {
		end()
		return nil, failed(err)
	}
	sess, err := s.Terms.Open(userID, title, kind, cwd, started, s.childEnv(found.Path, TokenVar+"="+token), cols, rows)
	if err != nil {
		end()
		return nil, failed(err)
	}
	sess.OnClose(end)
	return sess, nil
}

func (s *Service) ClaudeOpen(ctx context.Context, userID, prompt, tab string, fresh bool, resume string, cols, rows int) (*Session, bool, error) {
	prompt = strings.TrimSpace(prompt)
	running := s.Terms.RunningClaude(userID)
	if named := s.Terms.Get(userID, tab); named != nil && named.Kind == "claude" && named.Snapshot().Alive {
		running = named
	}
	if running != nil && !fresh && resume == "" {
		if prompt != "" {
			running.Write([]byte(pasteOn + prompt + pasteOff + "\r"))
		}
		return running, false, nil
	}
	sess, err := s.openClaude(ctx, userID, prompt, resume, cols, rows)
	return sess, true, err
}
