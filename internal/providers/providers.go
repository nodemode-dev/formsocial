package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	SettingProviders = "providers"
	SettingAssistant = "assistant"
	settingOllama    = "ollama.model"
)

type Preset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Local   bool   `json:"local"`
}

var Presets = []Preset{
	{ID: "opencode-zen", Name: "OpenCode", BaseURL: "https://opencode.ai/inference/openai/v1"},
	{ID: "opencode-go", Name: "OpenCode Go", BaseURL: "https://opencode.ai/zen/go/v1"},
	{ID: "anthropic", Name: "Anthropic", BaseURL: "https://api.anthropic.com/v1"},
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1"},
	{ID: "xai", Name: "xAI", BaseURL: "https://api.x.ai/v1"},
	{ID: "google", Name: "Google", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	{ID: "ollama", Name: "Ollama", BaseURL: "http://127.0.0.1:11434/v1", Local: true},
	{ID: "lmstudio", Name: "LM Studio", BaseURL: "http://127.0.0.1:1234/v1", Local: true},
}

const (
	opencodeInference = "https://opencode.ai/inference/"
	opencodeOldZen    = "https://opencode.ai/zen/v1"
	opencodeModels    = "https://opencode.ai/inference/v1/models"
	opencodeMessages  = "https://opencode.ai/inference/anthropic/v1/messages"
	maxCustom         = 20
	maxBody           = 8 << 20
)

type Entry struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	KeyRef  string `json:"key_ref"`
}

type Setting struct {
	Active string  `json:"active"`
	List   []Entry `json:"list"`
}

type Assistant struct {
	Enabled bool `json:"enabled"`
}

func KeyRef(id string) string { return "provider:" + id }

func preset(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

type Service struct {
	settings contract.Settings
	secrets  contract.Secrets
	ollama   func() string
	client   *http.Client

	mu       sync.Mutex
	messages map[string]map[string]bool
}

func New(settings contract.Settings, secrets contract.Secrets, ollama func() string) *Service {
	return &Service{settings: settings, secrets: secrets, ollama: ollama, client: &http.Client{Timeout: 180 * time.Second}, messages: map[string]map[string]bool{}}
}

func (s *Service) saved(ctx context.Context) (Setting, Assistant, bool, error) {
	var p Setting
	var a Assistant
	raw, err := s.settings.Get(ctx, SettingProviders)
	if err != nil {
		return p, a, false, err
	}
	had := strings.TrimSpace(raw) != ""
	if had && json.Unmarshal([]byte(raw), &p) != nil {
		p = Setting{}
	}
	if rawA, err := s.settings.Get(ctx, SettingAssistant); err == nil && strings.TrimSpace(rawA) != "" {
		_ = json.Unmarshal([]byte(rawA), &a)
	}
	return p, a, had, nil
}

func (s *Service) Current(ctx context.Context) (Setting, Assistant, error) {
	saved, a, had, err := s.saved(ctx)
	if err != nil {
		return Setting{}, Assistant{}, err
	}
	if !had {
		if model, _ := s.settings.Get(ctx, settingOllama); strings.TrimSpace(model) != "" {
			saved.List = append(saved.List, Entry{ID: "ollama", Kind: "preset", Model: strings.TrimSpace(model), BaseURL: strings.TrimRight(s.ollama(), "/") + "/v1"})
		}
	}
	out := Setting{Active: saved.Active, List: []Entry{}}
	byID := map[string]Entry{}
	for _, e := range saved.List {
		byID[e.ID] = e
	}
	for _, p := range Presets {
		e := Entry{ID: p.ID, Kind: "preset", Name: p.Name, BaseURL: p.BaseURL, KeyRef: KeyRef(p.ID)}
		if p.Local && p.ID == "ollama" {
			e.BaseURL = strings.TrimRight(s.ollama(), "/") + "/v1"
		}
		if kept, ok := byID[p.ID]; ok {
			e.Model = kept.Model
			if p.Local && kept.BaseURL != "" {
				e.BaseURL = kept.BaseURL
			}
			if p.ID == "opencode-zen" && strings.TrimRight(kept.BaseURL, "/") == opencodeOldZen {
				e.BaseURL = opencodeOldZen
			}
		}
		out.List = append(out.List, e)
	}
	for _, e := range saved.List {
		if e.Kind == "custom" {
			e.KeyRef = KeyRef(e.ID)
			out.List = append(out.List, e)
		}
	}
	if _, ok := find(out, out.Active); !ok {
		out.Active = ""
	}
	return out, a, nil
}

func find(p Setting, id string) (Entry, bool) {
	for _, e := range p.List {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

func (s *Service) Save(ctx context.Context, in Setting, a Assistant) error {
	out := Setting{Active: in.Active, List: []Entry{}}
	seen := map[string]bool{}
	custom := 0
	for _, e := range in.List {
		e.ID, e.Name, e.BaseURL, e.Model = strings.TrimSpace(e.ID), strings.TrimSpace(e.Name), strings.TrimRight(strings.TrimSpace(e.BaseURL), "/"), strings.TrimSpace(e.Model)
		if e.ID == "" || seen[e.ID] || len(e.ID) > 64 || strings.ContainsAny(e.ID, " /\\:") {
			return errors.New("each provider needs its own id of at most 64 characters without spaces, slashes or colons")
		}
		seen[e.ID] = true
		if len(e.Name) > 80 || len(e.Model) > 200 {
			return errors.New("a provider's name is at most 80 characters and its model at most 200")
		}
		p, isPreset := preset(e.ID)
		switch {
		case isPreset:
			e.Kind, e.Name = "preset", p.Name
			if !p.Local && !(p.ID == "opencode-zen" && e.BaseURL == opencodeOldZen) {
				e.BaseURL = p.BaseURL
			}
		case e.Kind == "custom":
			custom++
			if custom > maxCustom {
				return fmt.Errorf("at most %d providers of your own", maxCustom)
			}
			if e.Name == "" {
				return errors.New("a provider of your own needs a name")
			}
		default:
			return fmt.Errorf("%q is not a preset; a provider of your own has kind custom", e.ID)
		}
		if err := checkBase(e.BaseURL); err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
		e.KeyRef = KeyRef(e.ID)
		out.List = append(out.List, e)
	}
	if out.Active != "" && !seen[out.Active] {
		return fmt.Errorf("the active provider %q is not in the list", out.Active)
	}
	rawP, _ := json.Marshal(out)
	rawA, _ := json.Marshal(a)
	if err := s.settings.Set(ctx, SettingProviders, string(rawP)); err != nil {
		return err
	}
	return s.settings.Set(ctx, SettingAssistant, string(rawA))
}

func checkBase(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return errors.New("the base URL must be an http:// or https:// address without a user name")
	}
	return nil
}

func (s *Service) HasKey(ctx context.Context, p Setting) (map[string]bool, map[string]string, error) {
	out, ends := map[string]bool{}, map[string]string{}
	for _, e := range p.List {
		ok, end, err := s.secrets.Known(ctx, KeyRef(e.ID))
		if err != nil {
			return out, ends, err
		}
		out[e.ID], ends[e.ID] = ok, end
	}
	return out, ends, nil
}

func (s *Service) SetKey(ctx context.Context, id, key string) error {
	p, _, err := s.Current(ctx)
	if err != nil {
		return err
	}
	if _, ok := find(p, id); !ok {
		return fmt.Errorf("no provider %q", id)
	}
	key = strings.TrimSpace(key)
	if len(key) > 4096 || strings.ContainsAny(key, "\r\n") {
		return errors.New("a key is one line of at most 4096 characters")
	}
	if key == "" {
		return s.secrets.Delete(ctx, KeyRef(id))
	}
	return s.secrets.Put(ctx, KeyRef(id), key)
}

func (s *Service) key(ctx context.Context, id string) (string, error) {
	v, _, err := s.secrets.Get(ctx, KeyRef(id))
	return v, err
}

type ProviderError struct{ Message string }

func (e *ProviderError) Error() string { return e.Message }

func (s *Service) send(ctx context.Context, method, target string, header http.Header, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return nil, err
	}
	req.Header = header
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &ProviderError{Message: "the provider could not be reached at " + hostOf(target)}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, &ProviderError{Message: "the provider's answer was cut off"}
	}
	if resp.StatusCode/100 != 2 {
		return nil, &ProviderError{Message: fmt.Sprintf("the provider answered %d: %s", resp.StatusCode, said(raw))}
	}
	return raw, nil
}

func hostOf(target string) string {
	if u, err := url.Parse(target); err == nil {
		return u.Host
	}
	return "its address"
}

func said(raw []byte) string {
	var e struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
	}
	text := ""
	if json.Unmarshal(raw, &e) == nil {
		switch v := e.Error.(type) {
		case string:
			text = v
		case map[string]any:
			text, _ = v["message"].(string)
		}
		if text == "" {
			text = e.Message
		}
	}
	if text == "" {
		text = strings.TrimSpace(string(raw))
	}
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300])
	}
	if text == "" {
		return "no reason given"
	}
	return text
}

func anthropicPreset(e Entry) bool { return e.ID == "anthropic" }

func zen(e Entry) bool { return e.ID == "opencode-zen" }

func headers(e Entry, key string, messages bool) http.Header {
	h := http.Header{}
	if messages {
		h.Set("anthropic-version", "2023-06-01")
	}
	if key == "" {
		return h
	}
	if anthropicPreset(e) {
		h.Set("x-api-key", key)
	} else {
		h.Set("Authorization", "Bearer "+key)
	}
	return h
}

type Model struct {
	ID       string `json:"id"`
	Messages bool   `json:"messages"`
}

func (s *Service) Models(ctx context.Context, id string) ([]Model, error) {
	p, _, err := s.Current(ctx)
	if err != nil {
		return nil, err
	}
	e, ok := find(p, id)
	if !ok {
		return nil, fmt.Errorf("no provider %q", id)
	}
	key, err := s.key(ctx, id)
	if err != nil {
		return nil, err
	}
	target := e.BaseURL + "/models"
	if zen(e) && strings.HasPrefix(e.BaseURL, opencodeInference) {
		target = opencodeModels
	}
	raw, err := s.send(ctx, http.MethodGet, target, headers(e, key, anthropicPreset(e)), nil)
	if err != nil {
		return nil, err
	}
	var page struct {
		Data   []map[string]any `json:"data"`
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, &ProviderError{Message: "the provider's model list is not JSON"}
	}
	listed := map[string]bool{}
	out := []Model{}
	for _, row := range append(page.Data, page.Models...) {
		mid, _ := row["id"].(string)
		if mid == "" {
			mid, _ = row["name"].(string)
		}
		if mid == "" {
			continue
		}
		m := Model{ID: strings.TrimPrefix(mid, "models/"), Messages: anthropicPreset(e) || (zen(e) && saysMessages(row))}
		listed[m.ID] = m.Messages
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	s.mu.Lock()
	s.messages[e.BaseURL] = listed
	s.mu.Unlock()
	return out, nil
}

func saysMessages(row map[string]any) bool {
	if row["recommended_api"] == "messages" || row["api"] == "messages" {
		return true
	}
	if api, ok := row["api"].(map[string]any); ok {
		if _, has := api["messages"]; has {
			return true
		}
	}
	for _, k := range []string{"owned_by", "provider", "type", "format", "npm"} {
		if v, ok := row[k].(string); ok && strings.Contains(strings.ToLower(v), "anthropic") {
			return true
		}
	}
	return false
}

func (s *Service) wire(ctx context.Context, e Entry) string {
	if anthropicPreset(e) {
		return "messages"
	}
	if !zen(e) {
		return "chat"
	}
	if strings.HasPrefix(e.Model, "gpt-") {
		return "responses"
	}
	s.mu.Lock()
	listed, ok := s.messages[e.BaseURL]
	s.mu.Unlock()
	if !ok {
		if _, err := s.Models(ctx, e.ID); err == nil {
			s.mu.Lock()
			listed = s.messages[e.BaseURL]
			s.mu.Unlock()
		}
	}
	if listed[e.Model] {
		return "messages"
	}
	return "chat"
}

func (s *Service) Ready(ctx context.Context) (Entry, error) {
	p, a, err := s.Current(ctx)
	if err != nil {
		return Entry{}, err
	}
	if !a.Enabled {
		return Entry{}, errors.New("The assistant is off. Turn it on in Settings, Agents, Assistant.")
	}
	e, ok := find(p, p.Active)
	if !ok {
		return Entry{}, errors.New("No provider is chosen for the assistant. Choose one in Settings, Agents, Assistant.")
	}
	if e.Model == "" {
		return Entry{}, fmt.Errorf("%s has no model chosen. Choose one in Settings, Agents, Assistant.", e.Name)
	}
	return e, nil
}
