package formsecrets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/userfile"
)

const KnownFile = "keys.json"

type knownKey struct {
	Last4 string `json:"last4"`
}

func last4(value string) string {
	if len(value) < 8 || strings.HasPrefix(value, "{") {
		return ""
	}
	return value[len(value)-4:]
}

func (s *Store) knownPath() string { return filepath.Join(s.dataDir, KnownFile) }

func (s *Store) knownRead() (map[string]knownKey, bool) {
	raw, err := os.ReadFile(s.knownPath())
	if err != nil {
		return map[string]knownKey{}, false
	}
	found := map[string]knownKey{}
	if json.Unmarshal(raw, &found) != nil || found == nil {
		return map[string]knownKey{}, false
	}
	return found, true
}

func (s *Store) knownWrite(found map[string]knownKey) {
	raw, err := json.Marshal(found)
	if err != nil || privateDir(s.dataDir) != nil {
		return
	}
	_ = userfile.Write(s.knownPath(), raw)
}

func (s *Store) noteLocked(name, value string) {
	if s.held == nil {
		s.held = map[string]string{}
	}
	s.held[name] = value
	found, ok := s.knownRead()
	if !ok && !s.adoptLocked(found) {
		return
	}
	entry := knownKey{Last4: last4(value)}
	if had, listed := found[name]; ok && listed && had == entry {
		return
	}
	found[name] = entry
	s.knownWrite(found)
}

func (s *Store) dropLocked(name string) {
	delete(s.held, name)
	found, _ := s.knownRead()
	if _, listed := found[name]; listed {
		delete(found, name)
		s.knownWrite(found)
	}
}

func (s *Store) adoptLocked(found map[string]knownKey) bool {
	names, err := s.namesLocked()
	if err != nil {
		return false
	}
	for _, n := range names {
		found[n] = knownKey{}
	}
	return true
}

func (s *Store) Known(name string) (bool, string, error) {
	if err := checkName(name); err != nil {
		return false, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.held[name]; ok {
		return true, last4(v), nil
	}
	found, ok := s.knownRead()
	if !ok {
		names, err := s.namesLocked()
		if err != nil {
			return false, "", err
		}
		for _, n := range names {
			found[n] = knownKey{}
		}
		s.knownWrite(found)
	}
	entry, listed := found[name]
	return listed, entry.Last4, nil
}
