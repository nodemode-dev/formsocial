package graph

import "github.com/nodemode-dev/formsocial/internal/contract"

type step = contract.RecipeStep

func with(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func renderPublishSteps(dry bool) []step {
	pub := with("platforms", "all")
	if dry {
		pub["dry_run"] = "yes"
	}
	steps := []step{
		{ID: "render", Kind: "render", Name: "Render every size", With: with(), Needs: []string{}},
		{ID: "publish", Kind: "publish", Name: "Publish everywhere it fits", With: pub, Needs: []string{"render"}, OnFail: "continue"},
	}
	if !dry {
		steps = append(steps, step{ID: "mark", Kind: "set_status", Name: "Mark the post published", With: with("status", "published", "when", "{{steps.publish.published}}"), Needs: []string{"publish"}})
	}
	return steps
}

func builtins() []contract.Recipe {
	none := map[string]string{}
	return []contract.Recipe{
		{
			ID: "builtin-approved-publish", Name: "Approved: render, then publish everywhere it fits", TriggerKind: contract.TriggerPostApproved,
			Description: "When a post is approved, render every size, publish it to every platform it has a version for, and mark it published when at least one platform took it.",
			Graph:       contract.RecipeGraph{Trigger: none, If: none, Steps: renderPublishSteps(false)},
		},
		{
			ID: "builtin-publish-time", Name: "Publish at its time", TriggerKind: contract.TriggerPublishTime,
			Description: "When a scheduled post reaches its publish time, render every size, publish it everywhere it fits, and mark it published when at least one platform took it.",
			Graph:       contract.RecipeGraph{Trigger: none, If: none, Steps: renderPublishSteps(false)},
		},
		{
			ID: "builtin-x-discord", Name: "Post to X by compose link and Discord", TriggerKind: contract.TriggerManual,
			Description: "Prepares the X post as a compose link you open to finish posting, and posts to Discord at the same time.",
			Graph: contract.RecipeGraph{Trigger: none, If: none, Steps: []step{
				{ID: "x", Kind: "publish", Name: "X compose link", With: with("platform", "x"), Needs: []string{}, OnFail: "continue"},
				{ID: "discord", Kind: "publish", Name: "Post to Discord", With: with("platform", "discord"), Needs: []string{}, OnFail: "continue"},
			}},
		},
		{
			ID: "builtin-review-webhook", Name: "Tell a webhook when a review is requested", TriggerKind: contract.TriggerReviewRequested,
			Description: "Sends the post and the reviewer to one of your outgoing webhooks when someone asks for a review. Choose the webhook before you turn it on.",
			Graph: contract.RecipeGraph{Trigger: none, If: none, Steps: []step{
				{ID: "tell", Kind: "webhook", Name: "Send the review request", With: with("hook_id", "", "event", contract.EventReviewRequested, "message", "{{post.title}} is waiting for a review."), Needs: []string{}},
			}},
		},
		{
			ID: "builtin-github-release", Name: "GitHub release published: draft a post", TriggerKind: contract.TriggerHookReceived,
			Description: "When a GitHub incoming hook reports a published release, make a draft post from the release name and notes.",
			Graph: contract.RecipeGraph{
				Trigger: with("hook_kind", "github", "event", "release"),
				If:      with("trigger.action", "published"),
				Steps: []step{
					{ID: "draft", Kind: "draft_post", Name: "Draft a post from the release", With: with(
						"title", "{{trigger.release.name}}",
						"title_fallback", "Release {{trigger.release.tag_name}}",
						"caption", "{{trigger.release.body}}\n\n{{trigger.release.html_url}}",
					), Needs: []string{}},
				},
			},
		},
		{
			ID: "builtin-dry-run", Name: "Dry run everything", TriggerKind: contract.TriggerManual,
			Description: "Renders every size and prepares every platform without posting anything, so you can see what would happen.",
			Graph:       contract.RecipeGraph{Trigger: none, If: none, Steps: renderPublishSteps(true)},
		},
	}
}

func builtinByID(id string) (contract.Recipe, bool) {
	for _, r := range builtins() {
		if r.ID == id {
			return r, true
		}
	}
	return contract.Recipe{}, false
}
