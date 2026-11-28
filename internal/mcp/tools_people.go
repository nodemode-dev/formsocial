package mcp

import (
	"context"
	"encoding/json"
)

type person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Display string `json:"display"`
	Role    string `json:"role"`
}

func init() { toolGroup(4, (*Service).registerPeople) }

func (s *Service) registerPeople() {
	s.add(&Tool{Name: "people_list", Title: "List people", ReadOnly: true,
		Description: "The people who can sign in to this FormSocial, with id, name, display name and role (owner or member). Use it to find a reviewer id for review_request. Gives no passwords or tokens.",
		Handler:     s.peopleList})
}

func (s *Service) peopleList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	if s.d.Store == nil || s.d.Store.Read == nil {
		return nil, "", errMissing
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id, name, display, role FROM users ORDER BY created_at, name`)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []person{}
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.ID, &p.Name, &p.Display, &p.Role); err != nil {
			return nil, "", err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return map[string]any{"people": out}, plural(len(out), "person", "people") + ".", nil
}
