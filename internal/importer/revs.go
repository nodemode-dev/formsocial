package importer

import (
	"context"
	"encoding/json"
	"strings"
)

const settingVORevs = "import.vo.revs"

type revBook struct {
	on   bool
	revs map[string]int
}

func (s *Service) loadRevs(ctx context.Context) (*revBook, error) {
	b := &revBook{revs: map[string]int{}}
	st := s.d.Services.Settings
	if st == nil {
		return b, nil
	}
	b.on = true
	raw, err := st.Get(ctx, settingVORevs)
	if err != nil {
		return nil, err
	}
	if raw = strings.TrimSpace(raw); raw != "" {
		if err := json.Unmarshal([]byte(raw), &b.revs); err != nil {
			b.revs = map[string]int{}
		}
	}
	return b, nil
}

func (b *revBook) changed(id string, rev int) bool {
	if !b.on {
		return false
	}
	left, ok := b.revs[id]
	return ok && rev > left
}

func (s *Service) saveRevs(ctx context.Context, b *revBook) error {
	if !b.on {
		return nil
	}
	raw, err := json.Marshal(b.revs)
	if err != nil {
		return err
	}
	return s.d.Services.Settings.Set(ctx, settingVORevs, string(raw))
}
