package agentrun

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/agentlookup"
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/providers"
)

const (
	DockContract          = "2.3.1"
	SettingRemoteTerminal = "agents.remote_terminals"
	SettingOllamaModel    = "ollama.model"
)

type Service struct {
	d         *app.Deps
	Terms     *Terminals
	Claude    *Chats
	Ollama    *Chats
	Assistant *Chats
	Providers *providers.Service
	client    *http.Client
}

func New(d *app.Deps) (*Service, error) {
	sweepTabConfigs(d.Config.DataDir)
	sweepTabFolders(d.Config.DataDir)
	s := &Service{d: d, Terms: newTerminals(), Claude: newChats(), Ollama: newChats(), Assistant: newChats(), client: &http.Client{}}
	if d.Services != nil && d.Services.Settings != nil && d.Services.Secrets != nil {
		s.Providers = providers.New(d.Services.Settings, d.Services.Secrets, func() string { return strings.TrimRight(d.Config.Ollama, "/") })
	}
	return s, nil
}

func (s *Service) Stop() {
	s.Terms.CloseAll()
	s.Claude.cancelAll()
	s.Ollama.cancelAll()
	s.Assistant.cancelAll()
}

func (s *Service) EngineURL() string {
	host, port, err := net.SplitHostPort(s.d.Config.Addr)
	if err != nil {
		return "http://127.0.0.1:8790"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func (s *Service) OllamaURL() string {
	if s.Providers != nil {
		if p, _, err := s.Providers.Current(context.Background()); err == nil {
			for _, e := range p.List {
				if e.ID == "ollama" && e.BaseURL != "" {
					return strings.TrimSuffix(strings.TrimRight(e.BaseURL, "/"), "/v1")
				}
			}
		}
	}
	return strings.TrimRight(s.d.Config.Ollama, "/")
}

func local(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip"}

func direct(r *http.Request) bool {
	if r.TLS != nil {
		return false
	}
	for _, h := range forwardHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(peer); ip == nil || !ip.IsLoopback() {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Service) remoteAllowed(ctx context.Context) bool {
	if s.d.Services == nil || s.d.Services.Settings == nil {
		return false
	}
	v, err := s.d.Services.Settings.Get(ctx, SettingRemoteTerminal)
	return err == nil && strings.EqualFold(strings.TrimSpace(v), "on")
}

func sessionOnly(p *contract.Principal) error {
	if p == nil || p.Via != "session" {
		return httpx.Fail(http.StatusForbidden, "session_only", "Open the agent panel from the FormSocial window while you are signed in. A token cannot use it.")
	}
	return nil
}

func Android() bool { return runtime.GOOS == "android" }

func (s *Service) Gate(r *http.Request) error {
	p := contract.PrincipalFrom(r.Context())
	if err := sessionOnly(p); err != nil {
		return err
	}
	if Android() {
		return httpx.Fail(http.StatusForbidden, "terminal_off", "Terminals do not run inside FormSocial on Android. Claude Code, Codex, OpenCode and Grok Build start in Termux from the Termux agents tab, and the assistant answers through the provider you choose.")
	}
	if !(local(s.d.Config.Addr) && direct(r)) && !s.remoteAllowed(r.Context()) {
		return httpx.Fail(http.StatusForbidden, "terminal_off", "Terminals and agent programs only open when you use FormSocial on the computer it runs on. An owner can allow them from other computers by setting agents.remote_terminals to on. The Ollama chat still works.")
	}
	if p.Role != "owner" {
		return httpx.Fail(http.StatusForbidden, "owner_only", "Only an owner can open a terminal or an agent program. The Ollama chat still works.")
	}
	return nil
}

func (s *Service) ChatGate(r *http.Request) error {
	return sessionOnly(contract.PrincipalFrom(r.Context()))
}

func (s *Service) workFolder(userID string) (string, error) {
	name := filepath.Base(filepath.Clean("/" + userID))
	if name == "/" || name == "." || name == "" {
		name = "nobody"
	}
	dir := filepath.Join(s.d.Config.DataDir, agentFolder, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o700)
}

func (s *Service) childEnv(path string, extra ...string) []string {
	base := []string{}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "TERM" || k == "COLORTERM" || strings.HasPrefix(k, "FORMSOCIAL_") || strings.HasPrefix(k, "ELEVENLABS_") {
			continue
		}
		base = append(base, kv)
	}
	engine := s.EngineURL()
	add := append([]string{"TERM=xterm-256color", "COLORTERM=truecolor", "FORMSOCIAL_IN_TERMINAL=1", "FORMSOCIAL_URL=" + engine, MCPURLVar + "=" + engine + "/mcp"}, extra...)
	return agentlookup.ChildEnv(agentlookup.Child{Path: path, Base: base, ShellTimeout: 10 * time.Second, Extra: add})
}

func (s *Service) tabToken(ctx context.Context, userID, label string) (string, func(), error) {
	if s.d.Services == nil || s.d.Services.Auth == nil {
		return "", nil, httpx.Fail(http.StatusServiceUnavailable, "auth_missing", "Sign-in is not ready on the server yet. Try again in a moment.")
	}
	token, revoke, err := s.d.Services.Auth.IssueTabToken(ctx, userID, label)
	if err != nil {
		return "", nil, err
	}
	return token, revoke, nil
}
