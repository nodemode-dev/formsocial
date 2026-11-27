package agentrun

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const (
	dim   = "\x1b[2m"
	plain = "\x1b[0m"
	ask   = "\x1b[1m> \x1b[0m"
)

type virtualTerm struct {
	s       *Service
	model   string
	mcp     *mcpClient
	mu      sync.Mutex
	gen     int
	line    []rune
	pending []byte
	escape  bool
	busy    bool
	cancel  func()
	history []ollamaMessage
	atStart bool
}

func (s *Session) generation() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

func (s *Service) openOllama(ctx context.Context, userID string, cols, rows int) (*Session, error) {
	if st := s.OllamaStatus(ctx, true); !st.Installed {
		return nil, httpx.Fail(http.StatusBadRequest, "agent_missing", st.Said)
	}
	model, err := s.pickModel(ctx, "", nil)
	if err != nil {
		return nil, err
	}
	cwd, err := s.workFolder(userID)
	if err != nil {
		return nil, err
	}
	token, revoke, err := s.tabToken(ctx, userID, "Ollama tab in FormSocial")
	if err != nil {
		return nil, err
	}
	v := &virtualTerm{s: s, model: model, mcp: s.mcpFor(token)}
	sess, err := s.Terms.open(&Session{Title: "Ollama", Kind: "ollama", Cwd: cwd, owner: userID, virtual: v}, cols, rows)
	if err != nil {
		revoke()
		return nil, failed(err)
	}
	sess.OnClose(revoke)
	return sess, nil
}

func (v *virtualTerm) out(sess *Session, gen int, text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	v.mu.Lock()
	v.atStart = strings.HasSuffix(text, "\n")
	v.mu.Unlock()
	sess.emit([]byte(text), gen)
}

func (v *virtualTerm) begin(sess *Session) {
	gen := sess.generation()
	v.mu.Lock()
	v.gen, v.line, v.pending, v.escape, v.busy, v.cancel = gen, nil, nil, false, false, nil
	v.history = []ollamaMessage{{Role: "system", Content: ollamaNote}}
	v.mu.Unlock()
	v.out(sess, gen, dim+"Ollama, model "+v.model+". FormSocial's tools are ready. Type a message and press Enter. Ctrl+C stops an answer."+plain+"\n"+ask)
}

func (v *virtualTerm) end() {
	v.mu.Lock()
	cancel := v.cancel
	v.cancel, v.busy = nil, false
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (v *virtualTerm) input(sess *Session, p []byte) {
	v.mu.Lock()
	data := append(v.pending, p...)
	v.pending = nil
	gen, busy := v.gen, v.busy
	echo := strings.Builder{}
	var submit *string
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 && !utf8.FullRune(data) {
			v.pending = append([]byte(nil), data...)
			break
		}
		data = data[size:]
		switch {
		case v.escape:
			if r != '[' && r >= 0x40 && r <= 0x7e {
				v.escape = false
			}
		case r == 0x1b:
			v.escape = true
		case r == 0x03:
			if busy && v.cancel != nil {
				v.cancel()
			} else if !busy {
				v.line = nil
				echo.WriteString("^C\r\n" + ask)
			}
		case busy:
		case r == '\r' || r == '\n':
			text := strings.TrimSpace(string(v.line))
			v.line = nil
			echo.WriteString("\r\n")
			if text == "" {
				echo.WriteString(ask)
			} else {
				submit = &text
				busy = true
				v.busy = true
			}
		case r == 0x7f || r == 0x08:
			if n := len(v.line); n > 0 {
				v.line = v.line[:n-1]
				echo.WriteString("\b \b")
			}
		case r >= 0x20:
			v.line = append(v.line, r)
			echo.WriteRune(r)
		}
	}
	v.mu.Unlock()
	if echo.Len() > 0 {
		sess.emit([]byte(echo.String()), gen)
	}
	if submit != nil {
		go v.turn(sess, gen, *submit)
	}
}

func (v *virtualTerm) turn(sess *Session, gen int, text string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v.mu.Lock()
	v.cancel = cancel
	history := append(append([]ollamaMessage{}, v.history...), ollamaMessage{Role: "user", Content: text})
	v.mu.Unlock()
	newline := func() {
		v.mu.Lock()
		at := v.atStart
		v.mu.Unlock()
		if !at {
			v.out(sess, gen, "\n")
		}
	}
	list, err := v.mcp.tools(ctx)
	if err != nil {
		v.out(sess, gen, dim+"FormSocial's tools could not be listed, so the model answers without them."+plain+"\n")
	}
	h := hooks{
		text: func(t string) { v.out(sess, gen, t) },
		tool: func(_, name, input string) {
			newline()
			v.out(sess, gen, dim+"[tool "+name+" "+input+"]"+plain+"\n")
		},
		toolDone: func(_ string, failed bool) {
			if failed {
				v.out(sess, gen, dim+"[the tool reported an error]"+plain+"\n")
			}
		},
	}
	history, _, err = v.s.ollamaLoop(ctx, v.model, history, v.mcp, toolSpecs(list), h)
	newline()
	switch {
	case errors.Is(err, context.Canceled):
		v.out(sess, gen, dim+"Stopped."+plain+"\n")
	case err != nil:
		v.out(sess, gen, dim+err.Error()+plain+"\n")
	}
	v.mu.Lock()
	if v.gen == gen {
		if err == nil {
			v.history = trimHistory(history)
		}
		v.busy, v.cancel = false, nil
	}
	v.mu.Unlock()
	v.out(sess, gen, ask)
}
