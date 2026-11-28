package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func clampLimit(n int) int {
	if n <= 0 {
		return 50
	}
	return min(n, 200)
}

func orEmpty[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

type idArg struct {
	ID string `json:"id"`
}

type postArg struct {
	PostID string `json:"post_id"`
}

func init() { toolGroup(1, (*Service).registerRead) }

func (s *Service) registerRead() {
	s.add(&Tool{Name: "apps_list", Title: "List apps", ReadOnly: true,
		Description: "The apps (products) that posts are written about, with id, name, category and how the name is spoken. Use an app id to filter posts_list or to create a post.",
		Handler:     s.appsList})
	s.add(&Tool{Name: "posts_list", Title: "List posts", ReadOnly: true,
		Description: "Posts, newest first, with title, caption, status, app and series. Filter by status, app_id, series or words in the title and caption. Use post_get for one post's variants and assets.",
		Props: map[string]any{
			"status": enum("Only posts with this status", "draft", "in_review", "approved", "scheduled", "published", "archived"),
			"app_id": str("Only posts about this app"), "series": str("Only posts in this series"),
			"query": str("Words to find in the title or caption"), "limit": intp("Up to 200, default 50"),
			"after": str("Post id from the end of the last page, to read the next page"),
		},
		Handler: s.postsList})
	s.add(&Tool{Name: "post_get", Title: "Read a post", ReadOnly: true,
		Description: "One post with all its fields, its variants (one per platform, each with its character count and limit) and its attached assets. The rev is needed for post_update.",
		Props:       map[string]any{"id": str("Post id")}, Required: []string{"id"}, Handler: s.postGet})
	s.add(&Tool{Name: "platforms_list", Title: "List platforms", ReadOnly: true,
		Description: "The social platforms FormSocial knows, with each one's text limit, how much a link counts against it, the video shapes it takes and how posting works.",
		Handler:     s.platformsList})
	s.add(&Tool{Name: "post_measure", Title: "Measure post text", ReadOnly: true,
		Description: "Counts a text the way a platform counts it (links may count as a fixed length) and gives the platform's limit. Use it before saving a variant to check it fits.",
		Props:       map[string]any{"platform": str("Platform id from platforms_list"), "body": str("The post text"), "link": str("A link that goes with the text, if any")},
		Required:    []string{"platform", "body"}, Handler: s.postMeasure})
	s.add(&Tool{Name: "scripts_list", Title: "List scripts", ReadOnly: true,
		Description: "Voice-over scripts with their beats. Give post_id for the scripts of one post, or nothing for every script.",
		Props:       map[string]any{"post_id": str("Only the scripts of this post")}, Handler: s.scriptsList})
	s.add(&Tool{Name: "script_get", Title: "Read a script", ReadOnly: true,
		Description: "One script with its full read, voice, model, status, rev and beats (each beat has a time window, the words on screen, the line to speak and the chosen take).",
		Props:       map[string]any{"id": str("Script id")}, Required: []string{"id"}, Handler: s.scriptGet})
	s.add(&Tool{Name: "takes_list", Title: "List takes", ReadOnly: true,
		Description: "Generated audio takes (voice, sound effect or music) with status, duration, how far a voice take runs past its beat window, and credits spent. Filter by script, post or kind.",
		Props:       map[string]any{"script_id": str("Only takes for this script"), "post_id": str("Only takes for this post"), "kind": enum("Only this kind", "voice", "sfx", "music")},
		Handler:     s.takesList})
	s.add(&Tool{Name: "voices_list", Title: "List voices", ReadOnly: true,
		Description: "ElevenLabs voices on the account with id, name, category and labels. search keeps voices whose name contains the words; refresh asks ElevenLabs again instead of using the saved list.",
		Props:       map[string]any{"search": str("Words in the voice name"), "refresh": boolp("Fetch the list from ElevenLabs again")},
		Handler:     s.voicesList})
	s.add(&Tool{Name: "models_list", Title: "List speech models", ReadOnly: true,
		Description: "ElevenLabs models with their character limits and whether they speak and can change speed.",
		Handler:     s.modelsList})
	s.add(&Tool{Name: "elevenlabs_status", Title: "ElevenLabs status", ReadOnly: true,
		Description: "Whether an ElevenLabs key is set and, if so, the plan, credits used and left, when they reset and how many generations may run at once. Check this before generating.",
		Handler:     s.elevenStatus})
	s.add(&Tool{Name: "renders_list", Title: "List renders", ReadOnly: true,
		Description: "The renders of a post (its mix put onto each source video), with status, source asset, output asset and job.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.rendersList})
	s.add(&Tool{Name: "mix_get", Title: "Read a mix", ReadOnly: true,
		Description: "A post's audio mix: the layers (takes with start, gain, fades, ducking and looping), the ducking depth, loudness target and peak, and its rev for mix_save.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.mixGet})
	s.add(&Tool{Name: "reviews_queue", Title: "Review queue", ReadOnly: true,
		Description: "Open review requests waiting for a reviewer. Without reviewer_id it is the queue of the person this token acts for.",
		Props:       map[string]any{"reviewer_id": str("User id of the reviewer; default is you")}, Handler: s.reviewsQueue})
	s.add(&Tool{Name: "comments_list", Title: "List comments", ReadOnly: true,
		Description: "Comments on a post and on its variants, beats, takes and renders, with author, target and resolved state.",
		Props:       map[string]any{"post_id": str("Post id")}, Required: []string{"post_id"}, Handler: s.commentsList})
	s.add(&Tool{Name: "job_get", Title: "Read a job", ReadOnly: true,
		Description: "A background job's status (queued, running, done, failed, cancelled), progress from 0 to 1, latest note, result and error. Use job_wait to wait for the end.",
		Props:       map[string]any{"id": str("Job id")}, Required: []string{"id"}, Handler: s.jobGet})
	s.add(&Tool{Name: "job_wait", Title: "Wait for a job", ReadOnly: true,
		Description: "Waits until a job finishes or the timeout passes (default 60 seconds, at most 120), then returns its state. Call it again if the job is still running.",
		Props:       map[string]any{"id": str("Job id"), "timeout_seconds": intp("How long to wait, 1 to 120, default 60")},
		Required:    []string{"id"}, Handler: s.jobWait})
	s.add(&Tool{Name: "assets_list", Title: "List assets", ReadOnly: true,
		Description: "Media files in the library (videos, images, audio), newest first, with size, shape, duration and codecs.",
		Props:       map[string]any{"kind": enum("Only this kind", "video", "image", "audio"), "limit": intp("Up to 200, default 50"), "after": str("Asset id from the end of the last page")},
		Handler:     s.assetsList})
	s.add(&Tool{Name: "asset_get", Title: "Read an asset", ReadOnly: true,
		Description: "One media file's facts: kind, name, type, size, width, height, aspect, duration, frame rate, codecs and whether it has sound.",
		Props:       map[string]any{"id": str("Asset id")}, Required: []string{"id"}, Handler: s.assetGet})
	s.add(&Tool{Name: "review_export", Title: "Export for review", ReadOnly: true,
		Description: "The given posts written out as one Markdown document (captions, variants, scripts, review state and comments), for reading or sending to someone outside FormSocial.",
		Props:       map[string]any{"post_ids": strs("Post ids, in the order to write them")}, Required: []string{"post_ids"}, Handler: s.reviewExport})
	s.add(&Tool{Name: "accounts_list", Title: "List accounts", ReadOnly: true,
		Description: "The connected social accounts with platform, handle, label and whether the last check passed. Secrets are never shown.",
		Handler:     s.accountsList})
	s.add(&Tool{Name: "dictionary_get", Title: "Read the dictionary", ReadOnly: true,
		Description: "The pronunciation rules applied before text is spoken: each rule says which word to find and how to say it.",
		Handler:     s.dictionaryGet})
}

func (s *Service) appsList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	apps, err := svc.Apps(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"apps": orEmpty(apps)}, plural(len(apps), "app", "apps") + ".", nil
}

func (s *Service) postsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Status string `json:"status"`
		AppID  string `json:"app_id"`
		Series string `json:"series"`
		Query  string `json:"query"`
		Limit  int    `json:"limit"`
		After  string `json:"after"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	in.Limit = clampLimit(in.Limit)
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.List(ctx, contract.PostFilter{Status: in.Status, AppID: in.AppID, Series: in.Series, Query: in.Query, Limit: in.Limit, After: in.After})
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"posts": orEmpty(list)}, plural(len(list), "post", "posts") + ".", nil
}

func (s *Service) postGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	p, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	p.Variants, p.Assets = orEmpty(p.Variants), orEmpty(p.Assets)
	return p, fmt.Sprintf("Post %q, %s, rev %d, with %s and %s.", p.Title, p.Status, p.Rev, plural(len(p.Variants), "variant", "variants"), plural(len(p.Assets), "asset", "assets")), nil
}

func (s *Service) platformsList(_ context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.accounts()
	if err != nil {
		return nil, "", err
	}
	list := svc.Platforms()
	return map[string]any{"platforms": orEmpty(list)}, plural(len(list), "platform", "platforms") + ".", nil
}

func (s *Service) postMeasure(_ context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Platform string `json:"platform"`
		Body     string `json:"body"`
		Link     string `json:"link"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the platform", in.Platform); err != nil {
		return nil, "", err
	}
	svc, err := s.posts()
	if err != nil {
		return nil, "", err
	}
	count, limit := svc.Measure(in.Platform, in.Body, in.Link)
	fits := limit <= 0 || count <= limit
	line := fmt.Sprintf("%d of %d characters; it fits.", count, limit)
	if !fits {
		line = fmt.Sprintf("%d of %d characters; it is %d too long.", count, limit, count-limit)
	}
	return map[string]any{"count": count, "limit": limit, "fits": fits}, line, nil
}

func (s *Service) scriptsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	svc, err := s.scripts()
	if err != nil {
		return nil, "", err
	}
	var list []contract.Script
	if in.PostID != "" {
		list, err = svc.ForPost(ctx, in.PostID)
	} else {
		list, err = svc.List(ctx)
	}
	if err != nil {
		return nil, "", err
	}
	for i := range list {
		list[i].Beats = orEmpty(list[i].Beats)
	}
	return map[string]any{"scripts": orEmpty(list)}, plural(len(list), "script", "scripts") + ".", nil
}

func (s *Service) scriptGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the script id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.scripts()
	if err != nil {
		return nil, "", err
	}
	sc, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	sc.Beats = orEmpty(sc.Beats)
	return sc, fmt.Sprintf("Script %q, %s, rev %d, with %s.", sc.Title, sc.Status, sc.Rev, plural(len(sc.Beats), "beat", "beats")), nil
}

func (s *Service) reviewsQueue(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ReviewerID string `json:"reviewer_id"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if in.ReviewerID == "" {
		in.ReviewerID = caller(ctx).UserID
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Queue(ctx, in.ReviewerID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"reviews": orEmpty(list)}, plural(len(list), "review is", "reviews are") + " waiting.", nil
}

func (s *Service) commentsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.Comments(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	open := 0
	for _, c := range list {
		if !c.Resolved {
			open++
		}
	}
	return map[string]any{"comments": orEmpty(list)}, fmt.Sprintf("%s, %d open.", plural(len(list), "comment", "comments"), open), nil
}

func (s *Service) assetsList(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Kind  string `json:"kind"`
		Limit int    `json:"limit"`
		After string `json:"after"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	in.Limit = clampLimit(in.Limit)
	svc, err := s.media()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.List(ctx, in.Kind, in.Limit, in.After)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"assets": orEmpty(list)}, plural(len(list), "asset", "assets") + ".", nil
}

func (s *Service) assetGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the asset id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.media()
	if err != nil {
		return nil, "", err
	}
	a, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return a, fmt.Sprintf("%s %q.", a.Kind, a.Name), nil
}

func (s *Service) accountsList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.accounts()
	if err != nil {
		return nil, "", err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"accounts": orEmpty(list)}, plural(len(list), "account", "accounts") + ".", nil
}

func (s *Service) dictionaryGet(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.voice()
	if err != nil {
		return nil, "", err
	}
	rules, err := svc.Dictionary(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"rules": orEmpty(rules)}, plural(len(rules), "rule", "rules") + ".", nil
}
