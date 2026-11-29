package account

import (
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/post"
)

type Field struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Help     string `json:"help"`
	Secret   bool   `json:"secret"`
	FilledBy string `json:"filled_by"`
}

func lookup(id string) (contract.PlatformSpec, bool) {
	for _, p := range post.Specs() {
		if p.ID == id {
			return p, true
		}
	}
	return contract.PlatformSpec{}, false
}

func specs() []contract.PlatformSpec { return post.Specs() }

func (s *Service) fieldsFor(platform string) ([]Field, bool) {
	pub := s.d.Services.Publish
	if pub == nil {
		return []Field{}, false
	}
	c, ok := pub.Connector(platform)
	if !ok {
		return []Field{}, false
	}
	out := []Field{}
	for _, f := range c.Info().Fields {
		if f.Filled == "connector" || f.Name == "expires_at" {
			continue
		}
		out = append(out, Field{Name: f.Name, Label: f.Label, Help: f.Help, Secret: f.Secret, FilledBy: f.Filled})
	}
	return out, true
}
