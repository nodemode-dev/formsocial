package agentrun

import (
	"net/http"
	"os"
	"time"

	"github.com/nodemode-dev/formsocial/internal/agentlookup"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

func (s *Session) shows(text string) {
	s.mu.Lock()
	gen := s.gen
	s.mu.Unlock()
	s.emit([]byte(text), gen)
}

func (s *Session) ended() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.Alive || s.closed
}

func (s *Service) forgetPrograms() {
	agentlookup.Forget()
	agentCache.Lock()
	agentCache.out = nil
	agentCache.Unlock()
}

func (s *Service) Install(userID, kind string, cols, rows int) (*Session, error) {
	spec, known := agentlookup.Programs[kind]
	line := agentlookup.Install(kind, "")
	argv := agentlookup.InstallArgv(kind, nil, "")
	if !known || spec.Probe != "" || len(argv) == 0 {
		return nil, httpx.Fail(http.StatusNotFound, "no_install", "FormSocial has no install command for that program on this computer.")
	}
	title := "Install " + spec.Title
	tabs := s.Terms.List(userID)
	for i := range tabs {
		if tabs[i].Kind == "shell" && tabs[i].Alive && tabs[i].Title == title {
			if running := s.Terms.Get(userID, tabs[i].ID); running != nil {
				return running, nil
			}
		}
	}
	cwd, err := os.UserHomeDir()
	if err != nil || cwd == "" {
		if cwd, err = s.workFolder(userID); err != nil {
			return nil, err
		}
	}
	sess, err := s.Terms.Open(userID, title, "shell", cwd, argv, agentlookup.ShellEnv(s.childEnv("")), cols, rows)
	if err != nil {
		return nil, failed(err)
	}
	sess.shows("> " + line + "\r\n")
	go func() {
		for !sess.ended() {
			time.Sleep(time.Second)
		}
		s.forgetPrograms()
	}()
	return sess, nil
}
