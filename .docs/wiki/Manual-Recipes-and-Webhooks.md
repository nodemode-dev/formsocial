# Manual: Recipes and Webhooks

Recipes (Alt+Mod+5) are FormSocial's automations: when something happens (a post is approved, a scheduled post's time comes, a review is requested, a webhook arrives, or you press Run), a recipe runs its steps in order, such as render, publish, send a webhook, or wait. Webhooks tell other systems what happened in FormSocial, and let them start a recipe. Only the owner can change recipes.

## The recipe list

**Recipes** lists every recipe with its state:

- **On:** it runs when its trigger happens.
- **Off:** it runs only when you press Run now.

FormSocial ships six **Built in** recipes, all off until you turn them on: publish on approval, publish at the scheduled time, an X compose link plus a Discord post, a webhook when a review is requested, a draft post from a GitHub release, and a dry run of every platform. A built-in recipe can be turned off and **Reset** (to how it ships, and off) but not deleted. **New recipe** asks for a **Name** (for example "Tell the team chat when a post is published") and **Make it** creates an off, manual recipe with one note step to build on. A copy of a recipe starts off.

Settings, Publishing, **Run recipes at publish time** (on by default): every 30 seconds FormSocial looks for scheduled posts whose time has come and starts the recipes that wait for it. Turned off, nothing starts at publish time.

## Editing a recipe

Open a recipe to see its steps as a graph (**All Recipes** goes back):

- **Add Step** (or **New step**) adds a step: render, publish, webhook, set status, wait for a hook, wait some minutes, request review, export the review file, draft a post, or write a note.
- Each step has its options; text options take placeholders such as `{{post.title}}`.
- The recipe is checked as you edit (**Ready to save**, or the problems to fix). **Save Recipe** saves it (**Recipe saved.**).
- **Run Recipe Now...** starts it for a post you pick (**The run started.**).

[[Recipes-and-Webhooks]] lists every trigger, condition and step option.

## Runs

**Runs** lists each run of the open recipe. Pick one to read its **Run log**, with each step's **Input**, **Output** and **Error**. **Cancel the run** stops one that is waiting; a failed step can be run again. The log can be copied.

## Webhooks

**Webhooks...** (command palette) opens the hooks page.

- **Outgoing webhooks:** **New webhook** with an address and the events it gets (**Every event**, including ones added later, or a list). Each delivery shows Delivered or Failed and can be queued to send again. Each call is signed with the hook's secret; **Make a new secret** replaces it (shown once).
- **Incoming hooks:** **New incoming hook**, Generic or GitHub. FormSocial shows its address and its secret once (**Incoming hook made. Here is its secret**). A hook with no secret refuses every call. A GitHub hook starts the GitHub release recipe on a release.

Turning a hook off stops it without deleting it. An incoming hook needs FormSocial reachable from the sender, usually at a public address ([[Deploying-on-a-Private-Server]]). Settings, Publishing, **Let webhooks reach private addresses** allows outgoing hooks to addresses on your own network.

## Related

[[User-Manual]] · [[Manual-Publishing]] · [[Recipes-and-Webhooks]]
