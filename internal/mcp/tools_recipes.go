package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) recipeSvc() (contract.Recipes, error) {
	if v := s.d.Services.Recipes; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func init() {
	toolGroup(4, (*Service).registerRecipesRead)
	toolGroup(5, (*Service).registerRecipesWrite)
}

var graphSchema = obj("The recipe: trigger (map, for example {\"kind\":\"post.approved\"}), if (map of conditions) and steps. Each step has id, kind (from recipe_step_kinds), name, with (map of text values), needs (step ids that must finish first) and on_fail.", map[string]any{
	"trigger": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
	"if":      map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
	"steps": list("Steps in order", obj("One step", map[string]any{
		"id": str("Step id, unique in the recipe"), "kind": str("Step kind"), "name": str("Short name"),
		"with":    map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		"needs":   strs("Ids of steps that must finish first"),
		"on_fail": str("What to do when the step fails: stop or continue"),
	}, "id", "kind")),
})

func (s *Service) registerRecipesRead() {
	s.add(&Tool{Name: "recipes_list", Title: "List recipes", ReadOnly: true,
		Description: "Recipes: saved chains of steps that run when something happens (a post is approved, publish time, a hook arrives) or when started by hand. Each has name, trigger, whether it is on, whether it is built in and its rev.",
		Handler:     s.recipesList})
	s.add(&Tool{Name: "recipe_get", Title: "Read a recipe", ReadOnly: true,
		Description: "One recipe with its full graph (trigger, condition and steps) and its rev, which recipe_save needs.",
		Props:       map[string]any{"id": str("Recipe id")}, Required: []string{"id"}, Handler: s.recipeGet})
	s.add(&Tool{Name: "recipe_step_kinds", Title: "List recipe step kinds", ReadOnly: true,
		Description: "The kinds of step a recipe can use, each with a title, help text and the fields its with map takes. Read it before writing a recipe with recipe_save.",
		Handler:     s.recipeStepKinds})
	s.add(&Tool{Name: "runs_list", Title: "List recipe runs", ReadOnly: true,
		Description: "Recent runs of recipes, newest first, with status and times. Give recipe_id for one recipe, post_id for one post, or both. Use run_get for the steps.",
		Props: map[string]any{
			"recipe_id": str("Only runs of this recipe"), "post_id": str("Only runs for this post"), "limit": intp("Up to 200, default 50"),
		}, Handler: s.runsList})
	s.add(&Tool{Name: "run_get", Title: "Read a run", ReadOnly: true,
		Description: "One recipe run with its steps: each step's status, input, output, error and attempts. Use it to see where a run stopped.",
		Props:       map[string]any{"id": str("Run id")}, Required: []string{"id"}, Handler: s.runGet})
}

func (s *Service) registerRecipesWrite() {
	s.add(&Tool{Name: "recipe_save", Title: "Save a recipe", Owner: true, Idempotent: true,
		Description: "Owner only. Creates a recipe (leave id out) or changes one (give id and its rev from recipe_get); fields you leave out keep their value. A stale rev is refused. A new recipe starts off unless enabled is true. Read recipe_step_kinds first.",
		Props: map[string]any{
			"id": str("Recipe id; leave out to create"), "rev": intp("The recipe's current rev; needed with id"),
			"name": str("Recipe name"), "description": str("What the recipe does, in plain words"),
			"trigger_kind": str("post.approved, publish.time, hook.received, review.requested or manual"),
			"graph":        graphSchema, "enabled": boolp("Whether the recipe runs on its own"),
		}, Handler: s.recipeSave})
	s.add(&Tool{Name: "recipe_set_enabled", Title: "Turn a recipe on or off", Owner: true, Idempotent: true,
		Description: "Owner only. Turns a recipe on (it runs when its trigger happens, and may publish) or off. Changes nothing else.",
		Props:       map[string]any{"id": str("Recipe id"), "enabled": boolp("true to turn on, false to turn off")},
		Required:    []string{"id", "enabled"}, Handler: s.recipeSetEnabled})
	s.add(&Tool{Name: "recipe_delete", Title: "Delete a recipe", Owner: true,
		Description: "Owner only. Deletes a recipe the person made, stopping any run of it first; its run history is deleted with it. A built-in recipe cannot be deleted, so it is turned off instead and the result says so. This cannot be undone, so use it only when the person asked.",
		Props:       map[string]any{"id": str("Recipe id")}, Required: []string{"id"}, Handler: s.recipeDelete})
	s.add(&Tool{Name: "recipe_run", Title: "Run a recipe now",
		Description: "Starts a recipe by hand, for a post if the recipe needs one, with optional payload values (text to text) the steps can read. The steps really run, and a recipe may publish posts for real, so ask the person first. Returns the run; use run_get to follow it.",
		Props: map[string]any{
			"recipe_id": str("Recipe id"), "post_id": str("Post the run is about"),
			"payload": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "Values for the steps, text to text"},
		}, Required: []string{"recipe_id"}, Handler: s.recipeRun})
}

func (s *Service) recipesList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"recipes": orEmpty(list)}, plural(len(list), "recipe", "recipes") + ".", nil
}

func (s *Service) recipeGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the recipe id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	r, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"recipe": r}, fmt.Sprintf("Recipe %q, rev %d, is %s.", r.Name, r.Rev, onOff(r.Enabled)), nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (s *Service) recipeStepKinds(_ context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	list := svc.StepKinds()
	return map[string]any{"step_kinds": orEmpty(list)}, plural(len(list), "step kind", "step kinds") + ".", nil
}

func (s *Service) runsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		RecipeID string `json:"recipe_id"`
		PostID   string `json:"post_id"`
		Limit    int    `json:"limit"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Runs(ctx, in.RecipeID, in.PostID, clampLimit(in.Limit))
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"runs": orEmpty(list)}, plural(len(list), "run", "runs") + ".", nil
}

func (s *Service) runGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the run id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	r, err := svc.Run(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"run": r}, fmt.Sprintf("Run %s is %s with %s.", r.ID, r.Status, plural(len(r.Steps), "step", "steps")), nil
}

func (s *Service) recipeSave(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID          string                `json:"id"`
		Rev         *int                  `json:"rev"`
		Name        *string               `json:"name"`
		Description *string               `json:"description"`
		TriggerKind *string               `json:"trigger_kind"`
		Graph       *contract.RecipeGraph `json:"graph"`
		Enabled     *bool                 `json:"enabled"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	var r contract.Recipe
	if in.ID != "" {
		if in.Rev == nil {
			return nil, "", fail("give the recipe's rev from recipe_get")
		}
		if r, err = svc.Get(ctx, in.ID); err != nil {
			return nil, "", err
		}
		r.Rev = *in.Rev
	} else if in.Name == nil || *in.Name == "" {
		return nil, "", fail("give a name for the new recipe")
	}
	if in.Name != nil {
		r.Name = *in.Name
	}
	if in.Description != nil {
		r.Description = *in.Description
	}
	if in.TriggerKind != nil {
		r.TriggerKind = *in.TriggerKind
	}
	if in.Graph != nil {
		r.Graph = *in.Graph
	}
	if in.Enabled != nil {
		r.Enabled = *in.Enabled
	}
	saved, err := svc.Save(ctx, r)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"recipe": saved}, fmt.Sprintf("Saved recipe %q, now rev %d, %s.", saved.Name, saved.Rev, onOff(saved.Enabled)), nil
}

func (s *Service) recipeDelete(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID string `json:"id"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the recipe id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	remover, ok := svc.(interface {
		Delete(context.Context, string) (contract.Recipe, bool, error)
	})
	if !ok {
		return nil, "", errMissing
	}
	r, gone, err := remover.Delete(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if !gone {
		return map[string]any{"recipe": r, "deleted": false}, r.Name + " is built in, so it was turned off instead of deleted.", nil
	}
	return map[string]any{"recipe": r, "deleted": true}, r.Name + " was deleted.", nil
}

func (s *Service) recipeSetEnabled(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID      string `json:"id"`
		Enabled *bool  `json:"enabled"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the recipe id", in.ID); err != nil {
		return nil, "", err
	}
	if in.Enabled == nil {
		return nil, "", fail("say whether to turn it on (true) or off (false)")
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	r, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	r.Enabled = *in.Enabled
	saved, err := svc.Save(ctx, r)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"recipe": saved}, fmt.Sprintf("Recipe %q is now %s.", saved.Name, onOff(saved.Enabled)), nil
}

func (s *Service) recipeRun(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		RecipeID string            `json:"recipe_id"`
		PostID   string            `json:"post_id"`
		Payload  map[string]string `json:"payload"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the recipe id", in.RecipeID); err != nil {
		return nil, "", err
	}
	svc, err := s.recipeSvc()
	if err != nil {
		return nil, "", err
	}
	r, err := svc.Start(ctx, in.RecipeID, in.PostID, in.Payload)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"run": r}, fmt.Sprintf("Run %s started and is %s. Call run_get with id %s to follow it.", r.ID, r.Status, r.ID), nil
}
