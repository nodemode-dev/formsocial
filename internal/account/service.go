package account

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Service struct {
	d *app.Deps
}

var _ contract.Accounts = (*Service)(nil)

func New(d *app.Deps) (*Service, error) { return &Service{d: d}, nil }

func (s *Service) Platforms() []contract.PlatformSpec { return specs() }

const cols = `id, platform, handle, label, meta, state, checked_at`

func scan(row interface{ Scan(...any) error }) (contract.Account, error) {
	var a contract.Account
	var meta string
	if err := row.Scan(&a.ID, &a.Platform, &a.Handle, &a.Label, &meta, &a.State, &a.CheckedAt); err != nil {
		return a, err
	}
	a.Meta = map[string]string{}
	if meta != "" {
		_ = json.Unmarshal([]byte(meta), &a.Meta)
	}
	return a, nil
}

func (s *Service) List(ctx context.Context) ([]contract.Account, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+cols+` FROM accounts ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Account{}
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (contract.Account, error) {
	a, err := scan(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+cols+` FROM accounts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, httpx.Fail(http.StatusNotFound, "not_found", "no such account")
	}
	return a, err
}

func secretName(id string) string { return "account." + id }

func (s *Service) Credential(ctx context.Context, id string) (map[string]string, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	raw, found, err := s.d.Services.Secrets.Get(ctx, secretName(id))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, httpx.Fail(http.StatusConflict, "no_credential", "this account has no credential yet; paste one first")
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, httpx.Fail(http.StatusConflict, "bad_credential", "the stored credential cannot be read; paste it again")
	}
	return out, nil
}

type createIn struct {
	Platform string            `json:"platform"`
	Handle   string            `json:"handle"`
	Label    string            `json:"label"`
	Meta     map[string]string `json:"meta"`
}

func (s *Service) create(ctx context.Context, in createIn) (contract.Account, error) {
	if _, ok := lookup(in.Platform); !ok {
		return contract.Account{}, httpx.Fail(http.StatusBadRequest, "unknown_platform", "this platform is not known")
	}
	meta, err := json.Marshal(nonNil(in.Meta))
	if err != nil {
		return contract.Account{}, err
	}
	id := store.NewID()
	_, err = s.d.Store.Write.ExecContext(ctx, `INSERT INTO accounts (id, platform, handle, label, secret_name, meta, state, checked_at, created_at) VALUES (?, ?, ?, ?, ?, ?, 'unchecked', 0, ?)`,
		id, in.Platform, strings.TrimSpace(in.Handle), strings.TrimSpace(in.Label), secretName(id), string(meta), store.Now())
	if err != nil {
		return contract.Account{}, err
	}
	return s.Get(ctx, id)
}

type updateIn struct {
	Label  *string            `json:"label"`
	Handle *string            `json:"handle"`
	Meta   *map[string]string `json:"meta"`
}

func (s *Service) update(ctx context.Context, id string, in updateIn) (contract.Account, error) {
	a, err := s.Get(ctx, id)
	if err != nil {
		return a, err
	}
	if in.Label != nil {
		a.Label = strings.TrimSpace(*in.Label)
	}
	if in.Handle != nil {
		a.Handle = strings.TrimSpace(*in.Handle)
	}
	if in.Meta != nil {
		a.Meta = nonNil(*in.Meta)
	}
	meta, err := json.Marshal(nonNil(a.Meta))
	if err != nil {
		return a, err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE accounts SET label = ?, handle = ?, meta = ? WHERE id = ?`, a.Label, a.Handle, string(meta), id); err != nil {
		return a, err
	}
	return s.Get(ctx, id)
}

func (s *Service) setCredential(ctx context.Context, id string, cred map[string]string) (contract.Account, error) {
	a, err := s.Get(ctx, id)
	if err != nil {
		return a, err
	}
	clean := map[string]string{}
	pasted := 0
	if old, oerr := s.Credential(ctx, id); oerr == nil {
		for k, v := range old {
			clean[k] = v
		}
	}
	for k, v := range cred {
		if v = strings.TrimSpace(v); v != "" {
			clean[k] = v
			pasted++
		}
	}
	if pasted == 0 {
		return a, httpx.Fail(http.StatusBadRequest, "empty_credential", "paste at least one value")
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return a, err
	}
	if err := s.d.Services.Secrets.Put(ctx, secretName(id), string(raw)); err != nil {
		return a, err
	}
	if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE accounts SET state = 'unchecked', checked_at = 0 WHERE id = ?`, id); err != nil {
		return a, err
	}
	return s.Get(ctx, id)
}

func (s *Service) remove(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if err := s.d.Services.Secrets.Delete(ctx, secretName(id)); err != nil {
		return err
	}
	_, err := s.d.Store.Write.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	return err
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
