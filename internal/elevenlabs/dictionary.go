package elevenlabs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const dictionaryName = "formsocial"

type aliasRule struct {
	Type          string `json:"type"`
	Find          string `json:"string_to_replace"`
	Alias         string `json:"alias"`
	CaseSensitive bool   `json:"case_sensitive"`
}

type createDictBody struct {
	Name  string      `json:"name"`
	Rules []aliasRule `json:"rules"`
}

type setRulesBody struct {
	Rules []aliasRule `json:"rules"`
}

type dictReply struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
}

func (s *Service) SyncDictionary(ctx context.Context, rules []contract.DictionaryRule) error {
	set := s.d.Services.Settings
	if set == nil {
		return errors.New("elevenlabs: the settings service is not set")
	}
	list := make([]aliasRule, 0, len(rules))
	for _, r := range rules {
		find, say := strings.TrimSpace(r.Find), strings.TrimSpace(r.Say)
		if find == "" && say == "" {
			continue
		}
		if find == "" || say == "" {
			return httpx.Fail(http.StatusBadRequest, "bad_rule", "Each pronunciation rule needs both the text to find and what to say instead.")
		}
		list = append(list, aliasRule{Type: "alias", Find: find, Alias: say, CaseSensitive: r.CaseSensitive})
	}
	current, have := s.dictionary(ctx)
	if len(list) == 0 {
		if !have {
			return nil
		}
		return set.Set(ctx, contract.SettingDictionary, "")
	}
	var got dictReply
	var err error
	if have {
		got, err = s.setRules(ctx, current.ID, list)
		var f *httpx.Failure
		if errors.As(err, &f) && (f.Code == "elevenlabs_not_found" || f.Code == "elevenlabs_refused") {
			s.d.Log.Warn("could not replace the ElevenLabs dictionary rules; making a new dictionary", "code", f.Code)
			got, err = s.createDictionary(ctx, list)
		}
	} else {
		got, err = s.createDictionary(ctx, list)
	}
	if err != nil {
		return err
	}
	if got.ID == "" {
		got.ID = current.ID
	}
	if got.ID == "" {
		return httpx.Fail(http.StatusBadGateway, "elevenlabs_bad_answer", "ElevenLabs did not say which dictionary it saved.")
	}
	raw, err := json.Marshal(dictLocator{ID: got.ID, Version: got.VersionID})
	if err != nil {
		return err
	}
	return set.Set(ctx, contract.SettingDictionary, string(raw))
}

func (s *Service) createDictionary(ctx context.Context, rules []aliasRule) (dictReply, error) {
	rep, err := s.call(ctx, http.MethodPost, "/v1/pronunciation-dictionaries/add-from-rules", nil, createDictBody{Name: dictionaryName, Rules: rules})
	if err != nil {
		return dictReply{}, err
	}
	var out dictReply
	return out, decode(rep, &out)
}

func (s *Service) setRules(ctx context.Context, id string, rules []aliasRule) (dictReply, error) {
	rep, err := s.call(ctx, http.MethodPost, "/v1/pronunciation-dictionaries/"+url.PathEscape(id)+"/set-rules", nil, setRulesBody{Rules: rules})
	if err != nil {
		return dictReply{}, err
	}
	var out dictReply
	return out, decode(rep, &out)
}
