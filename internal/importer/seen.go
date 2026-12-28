package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

const settingSocialSeen = "import.social.seen"

type seenPost struct {
	Caption string `json:"c,omitempty"`
	Title   string `json:"t,omitempty"`
}

type seenBook struct {
	Posts   map[string]seenPost `json:"posts"`
	Folders map[string]string   `json:"folders"`
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (s *Service) loadSeen(ctx context.Context) (*seenBook, error) {
	b := &seenBook{}
	if st := s.d.Services.Settings; st != nil {
		raw, err := st.Get(ctx, settingSocialSeen)
		if err != nil {
			return nil, err
		}
		if raw = strings.TrimSpace(raw); raw != "" && json.Unmarshal([]byte(raw), b) != nil {
			b = &seenBook{}
		}
	}
	if b.Posts == nil {
		b.Posts = map[string]seenPost{}
	}
	if b.Folders == nil {
		b.Folders = map[string]string{}
	}
	return b, nil
}

func (s *Service) saveSeen(ctx context.Context, b *seenBook) error {
	st := s.d.Services.Settings
	if st == nil {
		return nil
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return st.Set(ctx, settingSocialSeen, string(raw))
}
