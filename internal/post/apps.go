package post

import (
	"context"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

func (s *Service) Apps(ctx context.Context) ([]contract.App, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id, name, category, spoken, position FROM apps ORDER BY position, name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []contract.App{}
	for rows.Next() {
		var a contract.App
		if err := rows.Scan(&a.ID, &a.Name, &a.Category, &a.Spoken, &a.Position); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) UpsertApp(ctx context.Context, a contract.App) error {
	a.ID = strings.TrimSpace(a.ID)
	a.Name = strings.TrimSpace(a.Name)
	if a.ID == "" {
		return httpx.Fail(http.StatusBadRequest, "id_needed", "Give the app an id, for example formcut.")
	}
	if a.Name == "" {
		return httpx.Fail(http.StatusBadRequest, "name_needed", "Give the app a name.")
	}
	_, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO apps (id, name, category, spoken, position) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, category = excluded.category, spoken = excluded.spoken, position = excluded.position`,
		a.ID, a.Name, strings.TrimSpace(a.Category), strings.TrimSpace(a.Spoken), a.Position)
	if err != nil {
		return err
	}
	s.publish(map[string]any{"app": a})
	return nil
}

func (s *Service) appExists(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	var n int
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return httpx.Fail(http.StatusBadRequest, "unknown_app", "That app is not in the app list. Pick one from the list or add it first.")
	}
	return nil
}
