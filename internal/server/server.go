package server

import (
	"context"
	"io/fs"
	"log/slog"
	"os"

	"github.com/nodemode-dev/formsocial/internal/account"
	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/auth"
	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/connector/bluesky"
	"github.com/nodemode-dev/formsocial/internal/connector/discord"
	"github.com/nodemode-dev/formsocial/internal/connector/instagram"
	"github.com/nodemode-dev/formsocial/internal/connector/reddit"
	"github.com/nodemode-dev/formsocial/internal/connector/threads"
	"github.com/nodemode-dev/formsocial/internal/connector/tiktok"
	"github.com/nodemode-dev/formsocial/internal/connector/x"
	"github.com/nodemode-dev/formsocial/internal/connector/youtube"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/dockapi"
	"github.com/nodemode-dev/formsocial/internal/elevenlabs"
	"github.com/nodemode-dev/formsocial/internal/events"
	"github.com/nodemode-dev/formsocial/internal/formsecrets"
	"github.com/nodemode-dev/formsocial/internal/graph"
	"github.com/nodemode-dev/formsocial/internal/hook"
	"github.com/nodemode-dev/formsocial/internal/importer"
	"github.com/nodemode-dev/formsocial/internal/job"
	"github.com/nodemode-dev/formsocial/internal/links"
	"github.com/nodemode-dev/formsocial/internal/mcp"
	"github.com/nodemode-dev/formsocial/internal/media"
	"github.com/nodemode-dev/formsocial/internal/post"
	"github.com/nodemode-dev/formsocial/internal/providers"
	"github.com/nodemode-dev/formsocial/internal/publish"
	"github.com/nodemode-dev/formsocial/internal/render"
	"github.com/nodemode-dev/formsocial/internal/review"
	"github.com/nodemode-dev/formsocial/internal/script"
	"github.com/nodemode-dev/formsocial/internal/secrets"
	"github.com/nodemode-dev/formsocial/internal/settings"
	"github.com/nodemode-dev/formsocial/internal/static"
	"github.com/nodemode-dev/formsocial/internal/store"
	"github.com/nodemode-dev/formsocial/internal/voice"
)

func Build(ctx context.Context, cfg config.Config, keys *formsecrets.Store, dist fs.FS, notice string, log *slog.Logger) (*app.Deps, []app.Module, error) {
	for _, dir := range []string{cfg.DataDir, cfg.MediaDir(), cfg.RenderDir(), cfg.AudioDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, nil, err
		}
	}
	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, nil, err
	}
	box, err := secrets.Open(ctx, keys, st, cfg.KeyFile, log)
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	hub := events.New()
	queue := job.New(st, hub)
	if err := queue.Recover(ctx); err != nil {
		st.Close()
		return nil, nil, err
	}
	authn := auth.New(st)
	authn.SetDesktopKey(cfg.DesktopKey)
	services := &contract.Services{Auth: authn, Secrets: box, Jobs: queue, Events: hub}
	deps := &app.Deps{Config: cfg, Store: st, Log: log, Dist: dist, Notice: notice, Services: services}

	modules := []app.Module{
		app.Health(),
		auth.Module(authn),
		events.Module(hub),
		job.Module(queue),
	}
	fail := func(err error) (*app.Deps, []app.Module, error) {
		st.Close()
		return nil, nil, err
	}

	settingsSvc, err := settings.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Settings = settingsSvc
	accountSvc, err := account.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Accounts = accountSvc
	postSvc, err := post.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Posts = postSvc
	mediaSvc, err := media.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Media = mediaSvc
	scriptSvc, err := script.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Scripts = scriptSvc
	importSvc, err := importer.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Importer = importSvc
	modules = append(modules,
		settings.Module(settingsSvc),
		account.Module(accountSvc),
		post.Module(postSvc),
		media.Module(mediaSvc),
		script.Module(scriptSvc),
		importer.Module(importSvc),
	)

	speechSvc, err := elevenlabs.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Speech = speechSvc
	voiceSvc, err := voice.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Voice = voiceSvc
	renderSvc, err := render.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Rendering = renderSvc
	if err := renderSvc.Recover(ctx); err != nil {
		return fail(err)
	}
	reviewSvc, err := review.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Reviews = reviewSvc
	modules = append(modules,
		elevenlabs.Module(speechSvc),
		voice.Module(voiceSvc),
		render.Module(renderSvc),
		review.Module(reviewSvc),
	)

	mcpSvc, err := mcp.New(deps)
	if err != nil {
		return fail(err)
	}
	dockSvc, err := dockapi.New(deps)
	if err != nil {
		return fail(err)
	}
	modules = append(modules, mcp.Module(mcpSvc), dockapi.Module(dockSvc))
	if p := dockSvc.Engine().Providers; p != nil {
		modules = append(modules, providers.Module(p))
	}

	hookSvc, err := hook.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Hooks = hookSvc
	linkSvc, err := links.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Links = linkSvc
	publishSvc, err := publish.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Publish = publishSvc
	if err := publishSvc.Recover(ctx); err != nil {
		return fail(err)
	}
	for _, c := range []contract.Connector{
		x.New(), youtube.New(), discord.New(), instagram.New(), threads.New(), reddit.New(), tiktok.New(), bluesky.New(),
	} {
		publishSvc.Register(c)
	}
	recipeSvc, err := graph.New(deps)
	if err != nil {
		return fail(err)
	}
	services.Recipes = recipeSvc
	modules = append(modules, hook.Module(hookSvc), links.Module(linkSvc), publish.Module(publishSvc), graph.Module(recipeSvc))

	modules = append(modules, static.Module())
	return deps, modules, nil
}
