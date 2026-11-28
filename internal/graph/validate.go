package graph

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type Problem struct {
	Step    string `json:"step"`
	Message string `json:"message"`
}

const maxSteps = 40

var (
	stepIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)
	postStatuses  = map[string]bool{"draft": true, "in_review": true, "approved": true, "scheduled": true, "published": true, "archived": true}
	ifKeys        = map[string]bool{"app_id": true, "series": true, "has_platform": true, "has_video": true, "status": true}
)

func badGraph(probs []Problem) error {
	return httpx.Fail(http.StatusBadRequest, "bad_graph", probs[0].Message)
}

func stepSays(id, format string, args ...any) Problem {
	return Problem{Step: id, Message: fmt.Sprintf("Step %q: ", id) + fmt.Sprintf(format, args...)}
}

func retries(onFail string) (int, bool) {
	switch onFail {
	case "", "stop", "continue":
		return 0, true
	}
	n, ok := strings.CutPrefix(onFail, "retry:")
	if !ok {
		return 0, false
	}
	v, err := strconv.Atoi(n)
	if err != nil || v < 1 || v > 5 {
		return 0, false
	}
	return v, true
}

func Check(trigger string, g contract.RecipeGraph, strict bool) []Problem {
	g = tidy(g)
	var probs []Problem
	add := func(p Problem) { probs = append(probs, p) }
	if !triggerKnown(trigger) {
		add(Problem{Message: fmt.Sprintf("The trigger %q is not one FormSocial knows. Use post.approved, review.requested, publish.time, hook.received or manual.", trigger)})
	}
	for k, v := range g.Trigger {
		if !triggerOption(trigger, k) {
			add(Problem{Message: fmt.Sprintf("The trigger option %q does not apply to %s. Remove it.", k, trigger)})
		}
		if k == "kind" && v != "" && v != trigger {
			add(Problem{Message: fmt.Sprintf("The trigger says %q in one place and %q in another. Make them the same.", v, trigger)})
		}
	}
	for k, v := range g.If {
		if strings.HasPrefix(k, "trigger.") && len(k) > len("trigger.") {
			continue
		}
		if !ifKeys[k] {
			add(Problem{Message: fmt.Sprintf("The condition %q is not one FormSocial knows. Use app_id, series, has_platform, has_video, status or trigger.<field>.", k)})
		}
		if k == "has_video" && v != "true" && v != "false" {
			add(Problem{Message: "The condition has_video must be true or false."})
		}
	}
	if len(g.Steps) == 0 {
		add(Problem{Message: "Add at least one step."})
		return probs
	}
	if len(g.Steps) > maxSteps {
		add(Problem{Message: fmt.Sprintf("A recipe can have at most %d steps. This one has %d.", maxSteps, len(g.Steps))})
		return probs
	}
	byID := map[string]contract.RecipeStep{}
	for i, st := range g.Steps {
		if !stepIDPattern.MatchString(st.ID) {
			add(Problem{Step: st.ID, Message: fmt.Sprintf("Step %d needs an id made of letters, digits, - or _ (up to 40), starting with a letter or digit.", i+1)})
			continue
		}
		if _, dup := byID[st.ID]; dup {
			add(stepSays(st.ID, "another step already has this id. Give each step its own id."))
			continue
		}
		byID[st.ID] = st
	}
	for _, st := range g.Steps {
		if _, ok := byID[st.ID]; !ok {
			continue
		}
		probs = append(probs, checkStep(st, byID, strict)...)
	}
	if c := cycle(g.Steps, byID); len(c) > 0 {
		add(Problem{Step: c[0], Message: fmt.Sprintf("Step %q: steps %s need each other in a circle, so none of them could ever start. Remove one of those needs.", c[0], quoteList(c))})
		return probs
	}
	for _, st := range g.Steps {
		if _, ok := byID[st.ID]; !ok {
			continue
		}
		up := ancestors(st.ID, byID)
		for name, val := range st.With {
			for _, ph := range placeholders(val) {
				if p, bad := checkPlaceholder(st.ID, name, ph, up, byID); bad {
					add(p)
				}
			}
		}
	}
	return probs
}

func checkStep(st contract.RecipeStep, byID map[string]contract.RecipeStep, strict bool) []Problem {
	var probs []Problem
	add := func(format string, args ...any) { probs = append(probs, stepSays(st.ID, format, args...)) }
	spec, ok := specFor(st.Kind)
	if !ok {
		add("the kind %q is not one FormSocial knows. Pick one from the step list.", st.Kind)
		return probs
	}
	if _, ok := retries(st.OnFail); !ok {
		add("on_fail must be stop, continue or retry:N with N from 1 to 5.")
	}
	for name := range st.With {
		if _, ok := spec.field(name); !ok {
			add("a %s step has no field %q. Remove it.", st.Kind, name)
		}
	}
	if strict {
		for _, f := range spec.fields {
			if f.required && strings.TrimSpace(st.With[f.name]) == "" {
				add("fill in %q (%s).", f.name, strings.ToLower(f.label))
			}
		}
	}
	plain := func(name string) (string, bool) {
		v := strings.TrimSpace(st.With[name])
		return v, v != "" && !strings.Contains(v, "{{")
	}
	if v, ok := plain("status"); ok && st.Kind == "set_status" && !postStatuses[v] {
		add("%q is not a post status. Use draft, in_review, approved, scheduled, published or archived.", v)
	}
	if v, ok := plain("minutes"); ok && st.Kind == "wait_minutes" {
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 10080 {
			add("minutes must be a whole number from 1 to 10080.")
		}
	}
	if v, ok := plain("timeout_minutes"); ok {
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 43200 {
			add("timeout_minutes must be a whole number from 1 to 43200.")
		}
	}
	if st.With["platform"] != "" && st.With["platforms"] != "" {
		add("fill in platform or platforms, not both.")
	}
	seen := map[string]bool{}
	for _, n := range st.Needs {
		switch {
		case n == st.ID:
			add("it cannot need itself.")
		case seen[n]:
			add("it lists %q twice in needs.", n)
		default:
			if _, ok := byID[n]; !ok {
				add("it needs %q, but there is no step with that id.", n)
			}
		}
		seen[n] = true
	}
	return probs
}

func checkPlaceholder(stepID, fieldName, ph string, up map[string]bool, byID map[string]contract.RecipeStep) (Problem, bool) {
	head, rest, _ := strings.Cut(ph, ".")
	switch head {
	case "post":
		switch rest {
		case "id", "title", "caption", "app_id", "series", "status", "publish_at":
			return Problem{}, false
		}
	case "trigger":
		if rest != "" {
			return Problem{}, false
		}
	case "run":
		if rest == "id" {
			return Problem{}, false
		}
	case "recipe":
		if rest == "id" || rest == "name" {
			return Problem{}, false
		}
	case "steps":
		id, key, _ := strings.Cut(rest, ".")
		if _, ok := byID[id]; !ok {
			return stepSays(stepID, "the field %q reads {{%s}}, but there is no step %q.", fieldName, ph, id), true
		}
		if !up[id] {
			return stepSays(stepID, "the field %q reads {{%s}}, so add %q to its needs. Otherwise it may run before %q has finished.", fieldName, ph, id, id), true
		}
		if key == "" {
			return stepSays(stepID, "the field %q reads {{%s}}. Name the output, for example {{steps.%s.published}}.", fieldName, ph, id), true
		}
		return Problem{}, false
	}
	return stepSays(stepID, "the field %q has the placeholder {{%s}}, which FormSocial does not know. Use post.*, trigger.*, steps.<id>.*, run.id or recipe.name.", fieldName, ph), true
}

func ancestors(id string, byID map[string]contract.RecipeStep) map[string]bool {
	seen := map[string]bool{}
	var visit func(string)
	visit = func(at string) {
		for _, n := range byID[at].Needs {
			if !seen[n] {
				seen[n] = true
				visit(n)
			}
		}
	}
	visit(id)
	return seen
}

func cycle(steps []contract.RecipeStep, byID map[string]contract.RecipeStep) []string {
	const (
		fresh = iota
		open
		closed
	)
	mark := map[string]int{}
	var path []string
	var found []string
	var visit func(string) bool
	visit = func(id string) bool {
		mark[id] = open
		path = append(path, id)
		for _, n := range byID[id].Needs {
			if _, ok := byID[n]; !ok {
				continue
			}
			switch mark[n] {
			case open:
				for i, p := range path {
					if p == n {
						found = append([]string{}, path[i:]...)
					}
				}
				return true
			case fresh:
				if visit(n) {
					return true
				}
			}
		}
		path = path[:len(path)-1]
		mark[id] = closed
		return false
	}
	for _, st := range steps {
		if _, ok := byID[st.ID]; ok && mark[st.ID] == fresh && visit(st.ID) {
			return found
		}
	}
	return nil
}

func quoteList(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = strconv.Quote(id)
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

func tidy(g contract.RecipeGraph) contract.RecipeGraph {
	if g.Trigger == nil {
		g.Trigger = map[string]string{}
	}
	if g.If == nil {
		g.If = map[string]string{}
	}
	if g.Steps == nil {
		g.Steps = []contract.RecipeStep{}
	}
	for i := range g.Steps {
		st := &g.Steps[i]
		st.ID = strings.TrimSpace(st.ID)
		st.Kind = strings.TrimSpace(st.Kind)
		st.OnFail = strings.TrimSpace(st.OnFail)
		if st.With == nil {
			st.With = map[string]string{}
		}
		if st.Needs == nil {
			st.Needs = []string{}
		}
	}
	return g
}
