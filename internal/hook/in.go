package hook

import (
	"context"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type inInput struct {
	Name    *string `json:"name"`
	Kind    *string `json:"kind"`
	Enabled *bool   `json:"enabled"`
}

func checkKind(k string) error {
	if k != "generic" && k != "github" {
		return httpx.Fail(http.StatusBadRequest, "bad_kind", "The kind is either generic or github.")
	}
	return nil
}

func (s *Service) createIn(ctx context.Context, base string, in inInput) (contract.HookIn, string, error) {
	if in.Name == nil {
		return contract.HookIn{}, "", httpx.Fail(http.StatusBadRequest, "missing", "Give the hook a name.")
	}
	name, err := cleanName(*in.Name)
	if err != nil {
		return contract.HookIn{}, "", err
	}
	kind := "generic"
	if in.Kind != nil {
		kind = *in.Kind
	}
	if err := checkKind(kind); err != nil {
		return contract.HookIn{}, "", err
	}
	enabled := in.Enabled == nil || *in.Enabled
	id := store.NewID()
	secret := newSecret()
	secretName := "hook.in." + id
	if err := s.d.Services.Secrets.Put(ctx, secretName, secret); err != nil {
		return contract.HookIn{}, "", err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO hooks_in (id, name, kind, secret_name, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?)`, id, name, kind, secretName, boolInt(enabled), store.Now()); err != nil {
		_ = s.d.Services.Secrets.Delete(ctx, secretName)
		return contract.HookIn{}, "", err
	}
	h, err := s.inHook(ctx, id, base)
	if err != nil {
		return contract.HookIn{}, "", err
	}
	s.publish("in", map[string]any{"hook": h.HookIn})
	return h.HookIn, secret, nil
}

func (s *Service) updateIn(ctx context.Context, id, base string, in inInput) (contract.HookIn, error) {
	h, err := s.inHook(ctx, id, base)
	if err != nil {
		return contract.HookIn{}, err
	}
	if in.Name != nil {
		if h.Name, err = cleanName(*in.Name); err != nil {
			return contract.HookIn{}, err
		}
	}
	if in.Kind != nil {
		if err := checkKind(*in.Kind); err != nil {
			return contract.HookIn{}, err
		}
		h.Kind = *in.Kind
	}
	if in.Enabled != nil {
		h.Enabled = *in.Enabled
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_in SET name = ?, kind = ?, enabled = ? WHERE id = ?`, h.Name, h.Kind, boolInt(h.Enabled), id); err != nil {
		return contract.HookIn{}, err
	}
	if h, err = s.inHook(ctx, id, base); err != nil {
		return contract.HookIn{}, err
	}
	s.publish("in", map[string]any{"hook": h.HookIn})
	return h.HookIn, nil
}

func (s *Service) deleteIn(ctx context.Context, id string) error {
	h, err := s.inHook(ctx, id, "")
	if err != nil {
		return err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM hooks_in WHERE id = ?`, id); err != nil {
		return err
	}
	_, _ = s.d.Store.Write.ExecContext(ctx, `DELETE FROM hook_deliveries WHERE hook_id = ? AND direction = 'in'`, id)
	if h.secretName != "" {
		_ = s.d.Services.Secrets.Delete(ctx, h.secretName)
	}
	s.publish("in_deleted", map[string]any{"id": id})
	return nil
}

func (s *Service) setInSecret(ctx context.Context, id, base string, in secretInput) (contract.HookIn, string, error) {
	if _, err := s.inHook(ctx, id, base); err != nil {
		return contract.HookIn{}, "", err
	}
	value, shown, err := pickSecret(in)
	if err != nil {
		return contract.HookIn{}, "", err
	}
	name := "hook.in." + id
	if err := s.d.Services.Secrets.Put(ctx, name, value); err != nil {
		return contract.HookIn{}, "", err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE hooks_in SET secret_name = ? WHERE id = ?`, name, id); err != nil {
		return contract.HookIn{}, "", err
	}
	h, err := s.inHook(ctx, id, base)
	if err != nil {
		return contract.HookIn{}, "", err
	}
	s.publish("in", map[string]any{"hook": h.HookIn})
	return h.HookIn, shown, nil
}
