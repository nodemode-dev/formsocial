package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const maxRules = 200

func defaultRules() []contract.DictionaryRule {
	return []contract.DictionaryRule{
		{Find: "formai.studio", Say: "form A I dot studio", CaseSensitive: false},
		{Find: "FormAT", Say: "format", CaseSensitive: true},
	}
}

func (s *Service) Dictionary(ctx context.Context) ([]contract.DictionaryRule, error) {
	raw, err := s.setting(ctx, SettingDictionaryRules)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return defaultRules(), nil
	}
	rules := []contract.DictionaryRule{}
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return nil, fmt.Errorf("stored pronunciation rules are not valid JSON: %w", err)
	}
	return rules, nil
}

func cleanRules(rules []contract.DictionaryRule) ([]contract.DictionaryRule, error) {
	if len(rules) > maxRules {
		return nil, httpx.Fail(http.StatusBadRequest, "too_many_rules", fmt.Sprintf("You can keep at most %d pronunciation rules.", maxRules))
	}
	out := []contract.DictionaryRule{}
	seen := map[string]bool{}
	for i, r := range rules {
		r.Find = strings.TrimSpace(r.Find)
		r.Say = strings.TrimSpace(r.Say)
		if r.Find == "" || r.Say == "" {
			return nil, httpx.Fail(http.StatusBadRequest, "rule_incomplete", fmt.Sprintf("Rule %d needs both a word to find and how to say it.", i+1))
		}
		key := r.Find
		if !r.CaseSensitive {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return nil, httpx.Fail(http.StatusBadRequest, "rule_twice", fmt.Sprintf("%q has more than one rule. Keep only one.", r.Find))
		}
		seen[key] = true
		out = append(out, r)
	}
	return out, nil
}

func (s *Service) SetDictionary(ctx context.Context, rules []contract.DictionaryRule) error {
	_, err := s.saveDictionary(ctx, rules)
	return err
}

func (s *Service) saveDictionary(ctx context.Context, rules []contract.DictionaryRule) (bool, error) {
	clean, err := cleanRules(rules)
	if err != nil {
		return false, err
	}
	if s.svc().Settings == nil {
		return false, fmt.Errorf("the settings service is not running")
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return false, err
	}
	if err := s.svc().Settings.Set(ctx, SettingDictionaryRules, string(raw)); err != nil {
		return false, err
	}
	sp := s.svc().Speech
	if sp == nil || !sp.Configured(ctx) {
		return false, nil
	}
	if err := sp.SyncDictionary(ctx, clean); err != nil {
		return false, err
	}
	return true, nil
}
