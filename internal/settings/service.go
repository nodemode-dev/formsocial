package settings

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/store"
)

type Service struct {
	d *app.Deps
}

var _ contract.Settings = (*Service)(nil)

func New(d *app.Deps) (*Service, error) { return &Service{d: d}, nil }

var allowed = map[string]bool{
	contract.SettingVoiceDefault: true,
	contract.SettingModelSpeech:  true,
	contract.SettingModelSFX:     true,
	contract.SettingModelMusic:   true,
	contract.SettingDictionary:   true,
	contract.SettingOutsideAgent: true,
	"voice.dictionary_rules":     true,
	"agents.remote_terminals":    true,
	"hooks.allow_private":        true,
	"publish.members":            true,
	"publish.dry_run":            true,
	"recipes.scheduler":          true,
	"import.vo.revs":             true,
	"ollama.model":               true,
	"ui.theme":                   true,
	"ui.accent":                  true,
}

var knownSecrets = []string{contract.SecretElevenLabsKey}

func (s *Service) Get(ctx context.Context, name string) (string, error) {
	var v string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT value FROM settings WHERE name = ?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Service) Set(ctx context.Context, name, value string) error {
	_, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO settings (name, value, updated_at) VALUES (?, ?, ?) ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, name, value, store.Now())
	return err
}

func (s *Service) all(ctx context.Context) (map[string]string, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT name, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Service) secretsSet(ctx context.Context) (map[string]bool, map[string]string, error) {
	out, ends := map[string]bool{}, map[string]string{}
	for _, name := range knownSecrets {
		found, end, err := s.d.Services.Secrets.Known(ctx, name)
		if err != nil {
			return nil, nil, err
		}
		out[name], ends[name] = found, end
	}
	return out, ends, nil
}

func (s *Service) setMany(ctx context.Context, values map[string]string) error {
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Strings(names)
	now := store.Now()
	return s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		for _, k := range names {
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings (name, value, updated_at) VALUES (?, ?, ?) ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, k, values[k], now); err != nil {
				return err
			}
		}
		return nil
	})
}
