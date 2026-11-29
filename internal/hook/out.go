package hook

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type outInput struct {
	Name    *string   `json:"name"`
	URL     *string   `json:"url"`
	Events  *[]string `json:"events"`
	Enabled *bool     `json:"enabled"`
}

func checkEvents(list []string) ([]string, error) {
	known := map[string]bool{"*": true}
	for _, e := range catalogue() {
		known[e.Name] = true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, e := range list {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue
		}
		if !known[e] {
			return nil, httpx.Fail(http.StatusBadRequest, "bad_event", "\""+clip(e, 60)+"\" is not an event FormSocial sends. Pick from the list, or * for all.")
		}
		seen[e] = true
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, httpx.Fail(http.StatusBadRequest, "no_events", "Pick at least one event, or * for all of them.")
	}
	return out, nil
}

func wants(events []string, event string) bool {
	for _, e := range events {
		if e == "*" || e == event {
			return true
		}
	}
	return false
}

func (s *Service) cleanURL(ctx context.Context, raw string) (string, error) {
	u, err := checkURL(raw, s.allowPrivate(ctx))
	if err != nil {
		return "", httpx.Fail(http.StatusBadRequest, "bad_url", "This address cannot be used: "+reason(err)+".")
	}
	return u.String(), nil
}

func (s *Service) CreateOutbound(ctx context.Context, name, address string, events []string) (contract.HookOut, string, error) {
	return s.createOut(ctx, outInput{Name: &name, URL: &address, Events: &events})
}

func (s *Service) createOut(ctx context.Context, in outInput) (contract.HookOut, string, error) {
	if in.Name == nil || in.URL == nil || in.Events == nil {
		return contract.HookOut{}, "", httpx.Fail(http.StatusBadRequest, "missing", "A hook needs a name, an address and a list of events.")
	}
	name, err := cleanName(*in.Name)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	u, err := s.cleanURL(ctx, *in.URL)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	events, err := checkEvents(*in.Events)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	enabled := in.Enabled == nil || *in.Enabled
	id := store.NewID()
	ev, _ := json.Marshal(events)
	secret := newSecret()
	secretName := "hook.out." + id
	if err := s.d.Services.Secrets.Put(ctx, secretName, secret); err != nil {
		return contract.HookOut{}, "", err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO hooks_out (id, name, url, secret_name, events, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, name, u, secretName, string(ev), boolInt(enabled), store.Now()); err != nil {
		_ = s.d.Services.Secrets.Delete(ctx, secretName)
		return contract.HookOut{}, "", err
	}
	h, err := s.outHook(ctx, id)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	s.publish("out", map[string]any{"hook": h.HookOut})
	return h.HookOut, secret, nil
}

func (s *Service) updateOut(ctx context.Context, id string, in outInput) (contract.HookOut, error) {
	h, err := s.outHook(ctx, id)
	if err != nil {
		return contract.HookOut{}, err
	}
	if in.Name != nil {
		if h.Name, err = cleanName(*in.Name); err != nil {
			return contract.HookOut{}, err
		}
	}
	if in.URL != nil {
		if h.URL, err = s.cleanURL(ctx, *in.URL); err != nil {
			return contract.HookOut{}, err
		}
	}
	if in.Events != nil {
		if h.Events, err = checkEvents(*in.Events); err != nil {
			return contract.HookOut{}, err
		}
	}
	failures := h.Failures
	if in.Enabled != nil {
		if *in.Enabled && !h.Enabled {
			failures = 0
		}
		h.Enabled = *in.Enabled
	}
	ev, _ := json.Marshal(h.Events)
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_out SET name = ?, url = ?, events = ?, enabled = ?, failures = ? WHERE id = ?`, h.Name, h.URL, string(ev), boolInt(h.Enabled), failures, id); err != nil {
		return contract.HookOut{}, err
	}
	if h, err = s.outHook(ctx, id); err != nil {
		return contract.HookOut{}, err
	}
	s.publish("out", map[string]any{"hook": h.HookOut})
	if h.Enabled {
		s.poke()
	}
	return h.HookOut, nil
}

func (s *Service) deleteOut(ctx context.Context, id string) error {
	h, err := s.outHook(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM hooks_out WHERE id = ?`, id); err != nil {
		return err
	}
	_, _ = s.d.Store.Write.ExecContext(ctx, `DELETE FROM hook_deliveries WHERE hook_id = ? AND direction = 'out'`, id)
	if h.secretName != "" {
		_ = s.d.Services.Secrets.Delete(ctx, h.secretName)
	}
	s.publish("out_deleted", map[string]any{"id": id})
	return nil
}

type secretInput struct {
	Value    string `json:"value"`
	Generate bool   `json:"generate"`
}

func pickSecret(in secretInput) (value string, shown string, err error) {
	if in.Generate {
		v := newSecret()
		return v, v, nil
	}
	v := strings.TrimSpace(in.Value)
	if len(v) < 16 {
		return "", "", httpx.Fail(http.StatusBadRequest, "weak_secret", "The secret is too short. Use at least 16 characters, or ask FormSocial to make one.")
	}
	if len(v) > 512 {
		return "", "", httpx.Fail(http.StatusBadRequest, "bad_secret", "The secret is too long. Keep it under 512 characters.")
	}
	return v, "", nil
}

func (s *Service) setOutSecret(ctx context.Context, id string, in secretInput) (contract.HookOut, string, error) {
	if _, err := s.outHook(ctx, id); err != nil {
		return contract.HookOut{}, "", err
	}
	value, shown, err := pickSecret(in)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	name := "hook.out." + id
	if err := s.d.Services.Secrets.Put(ctx, name, value); err != nil {
		return contract.HookOut{}, "", err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_out SET secret_name = ? WHERE id = ?`, name, id); err != nil {
		return contract.HookOut{}, "", err
	}
	h, err := s.outHook(ctx, id)
	if err != nil {
		return contract.HookOut{}, "", err
	}
	s.publish("out", map[string]any{"hook": h.HookOut})
	return h.HookOut, shown, nil
}
