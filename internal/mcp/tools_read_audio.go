package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) takesList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ScriptID string `json:"script_id"`
		PostID   string `json:"post_id"`
		Kind     string `json:"kind"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Takes(ctx, in.ScriptID, in.PostID, in.Kind)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"takes": orEmpty(list)}, plural(len(list), "take", "takes") + ".", nil
}

func (s *Service) voicesList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Search  string `json:"search"`
		Refresh bool   `json:"refresh"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.speech()
	if err != nil {
		return nil, "", err
	}
	all, err := svc.Voices(ctx, in.Refresh)
	if err != nil {
		return nil, "", err
	}
	words := strings.Fields(strings.ToLower(in.Search))
	out := []contract.Voice{}
	for _, v := range all {
		name := strings.ToLower(v.Name)
		keep := true
		for _, w := range words {
			if !strings.Contains(name, w) {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, v)
		}
	}
	return map[string]any{"voices": out}, plural(len(out), "voice", "voices") + ".", nil
}

func (s *Service) modelsList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.speech()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Models(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"models": orEmpty(list)}, plural(len(list), "model", "models") + ".", nil
}

func (s *Service) elevenStatus(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.speech()
	if err != nil {
		return nil, "", err
	}
	if !svc.Configured(ctx) {
		return map[string]any{"configured": false}, "No ElevenLabs key is set. A person can add one in Settings, ElevenLabs.", nil
	}
	sub, err := svc.Subscription(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"configured": true, "subscription": sub}, fmt.Sprintf("ElevenLabs is set up: plan %s, %d credits left of %d.", sub.Tier, sub.CreditsLeft, sub.CreditsLimit), nil
}

func (s *Service) rendersList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Renders(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"renders": orEmpty(list)}, plural(len(list), "render", "renders") + ".", nil
}

func (s *Service) mixGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	m, err := svc.Mix(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	m.Layers = orEmpty(m.Layers)
	return m, fmt.Sprintf("Mix with %s, rev %d.", plural(len(m.Layers), "layer", "layers"), m.Rev), nil
}
