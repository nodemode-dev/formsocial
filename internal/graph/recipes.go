package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const recipeCols = `id, name, description, trigger_kind, graph, enabled, builtin, rev, updated_at`

var errNoRecipe = httpx.Fail(http.StatusNotFound, "not_found", "No recipe has that id. It may have been deleted.")

func scanRecipe(row interface{ Scan(...any) error }) (contract.Recipe, error) {
	var r contract.Recipe
	var g string
	var en, bi int
	if err := row.Scan(&r.ID, &r.Name, &r.Description, &r.TriggerKind, &g, &en, &bi, &r.Rev, &r.UpdatedAt); err != nil {
		return r, err
	}
	r.Enabled, r.Builtin = en == 1, bi == 1
	_ = json.Unmarshal([]byte(g), &r.Graph)
	r.Graph = tidy(r.Graph)
	return r, nil
}

func (s *Service) List(ctx context.Context) ([]contract.Recipe, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+recipeCols+` FROM recipes ORDER BY builtin DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Recipe{}
	for rows.Next() {
		r, err := scanRecipe(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (contract.Recipe, error) {
	r, err := scanRecipe(s.d.Store.Read.QueryRowContext(ctx, `SELECT `+recipeCols+` FROM recipes WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, errNoRecipe
	}
	return r, err
}

func (s *Service) enabledFor(ctx context.Context, trigger string) ([]contract.Recipe, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+recipeCols+` FROM recipes WHERE enabled = 1 AND trigger_kind = ? ORDER BY name`, trigger)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contract.Recipe{}
	for rows.Next() {
		r, err := scanRecipe(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Save(ctx context.Context, r contract.Recipe) (contract.Recipe, error) {
	r.Name = strings.TrimSpace(r.Name)
	r.Graph = tidy(r.Graph)
	r.TriggerKind = strings.TrimSpace(r.TriggerKind)
	if r.TriggerKind == "" {
		r.TriggerKind = strings.TrimSpace(r.Graph.Trigger["kind"])
	}
	if r.Name == "" {
		return r, httpx.Fail(http.StatusBadRequest, "name_needed", "Give the recipe a name.")
	}
	if len(r.Name) > 120 {
		return r, httpx.Fail(http.StatusBadRequest, "name_too_long", "Keep the recipe name under 120 characters.")
	}
	strict := true
	var old contract.Recipe
	if r.ID != "" {
		var err error
		if old, err = s.Get(ctx, r.ID); err != nil {
			return r, err
		}
		strict = r.Enabled || old.TriggerKind != r.TriggerKind || !reflect.DeepEqual(old.Graph, r.Graph)
	}
	if probs := Check(r.TriggerKind, r.Graph, strict); len(probs) > 0 {
		return r, badGraph(probs)
	}
	body, err := json.Marshal(r.Graph)
	if err != nil {
		return r, err
	}
	now := store.Now()
	if r.ID == "" {
		id := store.NewID()
		_, err := s.d.Store.Write.ExecContext(ctx, `INSERT INTO recipes (id, name, description, trigger_kind, graph, enabled, builtin, rev, updated_at) VALUES (?, ?, ?, ?, ?, ?, 0, 1, ?)`,
			id, r.Name, r.Description, r.TriggerKind, string(body), boolInt(r.Enabled), now)
		if err != nil {
			return r, err
		}
		return s.Get(ctx, id)
	}
	res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE recipes SET name = ?, description = ?, trigger_kind = ?, graph = ?, enabled = ?, rev = rev + 1, updated_at = ? WHERE id = ? AND rev = ?`,
		r.Name, r.Description, r.TriggerKind, string(body), boolInt(r.Enabled), now, r.ID, r.Rev)
	if err != nil {
		return r, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return r, httpx.Fail(http.StatusConflict, "stale", "Someone changed this recipe since you opened it. Reload it and make your change again.")
	}
	return s.Get(ctx, r.ID)
}

func (s *Service) SetEnabled(ctx context.Context, id string, on bool) (contract.Recipe, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return r, err
	}
	if r.Enabled == on {
		return r, nil
	}
	r.Enabled = on
	return s.Save(ctx, r)
}

func (s *Service) Reset(ctx context.Context, id string) (contract.Recipe, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return r, err
	}
	def, ok := builtinByID(id)
	if !r.Builtin || !ok {
		return r, httpx.Fail(http.StatusConflict, "not_builtin", "Only built-in recipes can be reset. This one was made here, so there is nothing to go back to.")
	}
	body, err := json.Marshal(def.Graph)
	if err != nil {
		return r, err
	}
	_, err = s.d.Store.Write.ExecContext(ctx, `UPDATE recipes SET name = ?, description = ?, trigger_kind = ?, graph = ?, enabled = 0, rev = rev + 1, updated_at = ? WHERE id = ?`,
		def.Name, def.Description, def.TriggerKind, string(body), store.Now(), id)
	if err != nil {
		return r, err
	}
	return s.Get(ctx, id)
}

func (s *Service) seed(ctx context.Context) error {
	now := store.Now()
	for _, def := range builtins() {
		body, err := json.Marshal(def.Graph)
		if err != nil {
			return err
		}
		if _, err := s.d.Store.Write.ExecContext(ctx, `INSERT OR IGNORE INTO recipes (id, name, description, trigger_kind, graph, enabled, builtin, rev, updated_at) VALUES (?, ?, ?, ?, ?, 0, 1, 1, ?)`,
			def.ID, def.Name, def.Description, def.TriggerKind, string(body), now); err != nil {
			return err
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
