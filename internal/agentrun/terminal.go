package agentrun

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const scrollback = 256 * 1024

type Session struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Cwd     string `json:"cwd"`
	Alive   bool   `json:"alive"`
	Created int64  `json:"created_at"`

	owner   string
	argv    []string
	env     []string
	virtual *virtualTerm
	mu      sync.Mutex
	f       *os.File
	cmd     *exec.Cmd
	buf     []byte
	got     int64
	subs    map[chan []byte]struct{}
	gen     int
	cols    uint16
	rows    uint16

	closed  bool
	onClose []func()
}

func (s *Session) OnClose(fn func()) {
	s.mu.Lock()
	if !s.closed {
		s.onClose = append(s.onClose, fn)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	fn()
}

type Terminals struct {
	mu       sync.Mutex
	sessions map[string]*Session
}

func newTerminals() *Terminals { return &Terminals{sessions: map[string]*Session{}} }

func loginShell() []string {
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("powershell.exe"); err == nil {
			return []string{p, "-NoLogo"}
		}
		if c := os.Getenv("COMSPEC"); c != "" {
			return []string{c}
		}
		return []string{"cmd.exe"}
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		if p, err := exec.LookPath("bash"); err == nil {
			sh = p
		} else {
			sh = "/bin/sh"
		}
	}
	return []string{sh, "-l"}
}

var errNoPTY = errors.New("terminals need macOS or Linux on the computer FormSocial runs on")

func (t *Terminals) open(s *Session, cols, rows int) (*Session, error) {
	if runtime.GOOS == "windows" && s.virtual == nil {
		return nil, errNoPTY
	}
	if st, err := os.Stat(s.Cwd); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("the working folder %s is missing", s.Cwd)
	}
	s.ID, s.Created, s.subs = store.NewID(), time.Now().UnixMilli(), map[chan []byte]struct{}{}
	s.cols, s.rows = clamp(cols, 10, 500, 100), clamp(rows, 4, 300, 30)
	if s.virtual == nil && len(s.argv) == 0 {
		s.argv = loginShell()
	}
	if err := s.spawn(); err != nil {
		return nil, err
	}
	t.mu.Lock()
	if s.Title == "" {
		s.Title = fmt.Sprintf("Terminal %d", len(t.sessions)+1)
	}
	t.sessions[s.ID] = s
	t.mu.Unlock()
	return s, nil
}

func (t *Terminals) Open(owner, title, kind, cwd string, argv, env []string, cols, rows int) (*Session, error) {
	return t.open(&Session{Title: title, Kind: kind, Cwd: cwd, owner: owner, argv: argv, env: env}, cols, rows)
}

func clamp(v, lo, hi, def int) uint16 {
	if v <= 0 {
		v = def
	}
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return uint16(v)
}

func (s *Session) spawn() error {
	if s.virtual != nil {
		s.mu.Lock()
		s.Alive = true
		s.mu.Unlock()
		s.virtual.begin(s)
		return nil
	}
	cmd := exec.Command(s.argv[0], s.argv[1:]...)
	cmd.Dir = s.Cwd
	cmd.Env = s.env
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: s.cols, Rows: s.rows})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.f, s.cmd, s.Alive = f, cmd, true
	gen := s.gen
	s.mu.Unlock()
	go s.pump(f, cmd, gen)
	return nil
}

func (s *Session) emit(data []byte, gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	s.buf = append(s.buf, data...)
	s.got += int64(len(data))
	if over := len(s.buf) - scrollback; over > 0 {
		s.buf = append([]byte(nil), s.buf[over:]...)
	}
	for ch := range s.subs {
		select {
		case ch <- data:
		default:
		}
	}
	return true
}

func (s *Session) pump(f *os.File, cmd *exec.Cmd, gen int) {
	chunk := make([]byte, 32*1024)
	for {
		n, err := f.Read(chunk)
		if n > 0 && !s.emit(append([]byte(nil), chunk[:n]...), gen) {
			_ = cmd.Wait()
			return
		}
		if err != nil {
			break
		}
	}
	_ = cmd.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return
	}
	s.Alive = false
	for ch := range s.subs {
		close(ch)
		delete(s.subs, ch)
	}
}

func (s *Session) Attach() (chan []byte, []byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan []byte, 512)
	backlog := append([]byte(nil), s.buf...)
	if s.Alive {
		s.subs[ch] = struct{}{}
	} else {
		close(ch)
	}
	return ch, backlog, s.Alive
}

func (s *Session) Detach(ch chan []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
}

func (s *Session) Write(p []byte) {
	s.mu.Lock()
	f, alive, v := s.f, s.Alive, s.virtual
	s.mu.Unlock()
	if !alive {
		return
	}
	if v != nil {
		v.input(s, p)
		return
	}
	if f != nil {
		_, _ = f.Write(p)
	}
}

func (s *Session) Resize(cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cols, s.rows = clamp(cols, 10, 500, 100), clamp(rows, 4, 300, 30)
	if s.Alive && s.f != nil {
		_ = pty.Setsize(s.f, &pty.Winsize{Cols: s.cols, Rows: s.rows})
	}
}

func (s *Session) stop() {
	s.halt(true)
	s.mu.Lock()
	hooks := s.onClose
	s.closed, s.onClose = true, nil
	s.mu.Unlock()
	for _, fn := range hooks {
		fn()
	}
}

func (s *Session) halt(dropSubs bool) {
	s.mu.Lock()
	s.gen++
	f, cmd, v := s.f, s.cmd, s.virtual
	if dropSubs {
		for ch := range s.subs {
			close(ch)
			delete(s.subs, ch)
		}
	}
	s.Alive = false
	s.mu.Unlock()
	if v != nil {
		v.end()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if f != nil {
		_ = f.Close()
	}
}

func (s *Session) Snapshot() Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Session{ID: s.ID, Title: s.Title, Kind: s.Kind, Cwd: s.Cwd, Alive: s.Alive, Created: s.Created}
}

func (t *Terminals) Restart(owner, id string) (*Session, error) {
	s := t.Get(owner, id)
	if s == nil {
		return nil, errNoTerminal
	}
	s.halt(false)
	s.mu.Lock()
	s.buf = []byte("\x1bc")
	for ch := range s.subs {
		select {
		case ch <- []byte("\x1bc"):
		default:
		}
	}
	s.mu.Unlock()
	return s, s.spawn()
}

func (t *Terminals) RunningClaude(owner string) *Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	var newest *Session
	for _, s := range t.sessions {
		if s.owner == owner && s.Kind == "claude" {
			s.mu.Lock()
			alive := s.Alive
			s.mu.Unlock()
			if alive && (newest == nil || s.Created > newest.Created || (s.Created == newest.Created && s.ID > newest.ID)) {
				newest = s
			}
		}
	}
	return newest
}

var errNoTerminal = errors.New("that terminal is closed")

func (t *Terminals) Get(owner, id string) *Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.sessions[id]
	if s == nil || s.owner != owner {
		return nil
	}
	return s
}

func (t *Terminals) List(owner string) []Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []Session{}
	for _, s := range t.sessions {
		if s.owner == owner {
			out = append(out, s.Snapshot())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created < out[j].Created
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (t *Terminals) Close(owner, id string) bool {
	t.mu.Lock()
	s := t.sessions[id]
	if s == nil || s.owner != owner {
		t.mu.Unlock()
		return false
	}
	delete(t.sessions, id)
	t.mu.Unlock()
	s.stop()
	return true
}

func (t *Terminals) CloseAll() {
	t.mu.Lock()
	all := t.sessions
	t.sessions = map[string]*Session{}
	t.mu.Unlock()
	for _, s := range all {
		s.stop()
	}
}
