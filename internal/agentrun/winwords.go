package agentrun

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/agentlookup"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	besideDir = ".formsocial-tab"
	pasteOn   = "\x1b[200~"
	pasteOff  = "\x1b[201~"
)

type claudeWords struct {
	path   string
	cfg    string
	note   string
	head   []string
	tail   []string
	prompt string
}

func (w claudeWords) argv(noteFlag, noteValue string, prompt bool) ([]string, error) {
	argv := append([]string{w.path}, w.head...)
	argv = append(argv, "--mcp-config", w.cfg, "--allowedTools", ToolPrefix, noteFlag, noteValue)
	argv = append(argv, w.tail...)
	if prompt && w.prompt != "" {
		argv = append(argv, w.prompt)
	}
	return launch(argv)
}

func spaced(word string) bool { return strings.ContainsAny(word, " \t") }

func privateFile(dir, name string, raw []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	return path, writePrivate(dir, path, raw)
}

func forgetFiles(files []string) {
	for _, f := range files {
		_ = os.Remove(f)
		if filepath.Base(filepath.Dir(f)) == besideDir {
			_ = os.Remove(filepath.Dir(f))
		}
	}
}

func (s *Service) startClaude(cwd string, w claudeWords) ([]string, string, []string, error) {
	argv, err := w.argv("--append-system-prompt", w.note, true)
	if err == nil || !agentlookup.Refused(err) || runtime.GOOS != "windows" {
		return argv, "", nil, err
	}
	files := []string{}
	note, err := privateFile(filepath.Join(s.d.Config.DataDir, configsDir), "note-"+store.NewID()+".txt", []byte(w.note))
	if err != nil {
		return nil, "", files, err
	}
	files = append(files, note)
	w.path, w.cfg, note = agentlookup.ShortName(w.path), agentlookup.ShortName(w.cfg), agentlookup.ShortName(note)
	if spaced(w.cfg) || spaced(note) {
		near := filepath.Join(cwd, besideDir)
		for i, from := range []string{w.cfg, note} {
			raw, err := os.ReadFile(from)
			if err != nil {
				return nil, "", files, err
			}
			copied, err := privateFile(near, store.NewID()+filepath.Ext(from), raw)
			if err != nil {
				return nil, "", files, err
			}
			files = append(files, copied)
			rel := filepath.Join(besideDir, filepath.Base(copied))
			if i == 0 {
				w.cfg = rel
			} else {
				note = rel
			}
		}
	}
	argv, err = w.argv("--append-system-prompt-file", note, true)
	if err == nil || w.prompt == "" || !agentlookup.Refused(err) {
		return argv, "", files, err
	}
	argv, err = w.argv("--append-system-prompt-file", note, false)
	return argv, w.prompt, files, err
}

func (s *Session) typeWhenReady(text string, limit time.Duration) {
	go func() {
		started, seen, still := time.Now(), int64(-1), time.Duration(0)
		for time.Since(started) < limit {
			time.Sleep(300 * time.Millisecond)
			s.mu.Lock()
			alive, now := s.Alive, s.got
			s.mu.Unlock()
			if !alive {
				return
			}
			if now > 0 && now == seen {
				still += 300 * time.Millisecond
			} else {
				still = 0
			}
			seen = now
			if still >= 1500*time.Millisecond {
				s.Write([]byte(pasteOn + text + pasteOff + "\r"))
				return
			}
		}
	}()
}
