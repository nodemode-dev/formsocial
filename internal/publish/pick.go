package publish

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type choice struct {
	Asset   *contract.Asset
	Render  bool
	Source  *contract.Asset
	Problem string
}

func takes(info contract.ConnectorInfo, kind string) bool {
	for _, m := range info.Media {
		if strings.Contains(strings.ToLower(m), kind) {
			return true
		}
	}
	return false
}

func (s *Service) PickAsset(ctx context.Context, post contract.Post, platform string) (*contract.Asset, error) {
	c, ok := s.Connector(platform)
	if !ok {
		return nil, httpx.Fail(http.StatusNotFound, "no_connector", fmt.Sprintf("FormSocial cannot post to %s yet.", s.platformName(platform)))
	}
	ch, err := s.pick(ctx, post, c.Info())
	if err != nil {
		return nil, err
	}
	return ch.Asset, nil
}

func (s *Service) pick(ctx context.Context, post contract.Post, info contract.ConnectorInfo) (choice, error) {
	if !takes(info, "video") && !takes(info, "image") {
		return choice{}, nil
	}
	if post.Assets == nil && post.ID != "" && s.d.Services.Posts != nil {
		full, err := s.d.Services.Posts.Get(ctx, post.ID)
		if err != nil {
			return choice{}, err
		}
		post = full
	}
	var clips, images []contract.Asset
	for _, a := range post.Assets {
		switch {
		case a.Kind == "video" && (a.Role == "" || a.Role == "clip"):
			clips = append(clips, a)
		case a.Kind == "image":
			images = append(images, a)
		}
	}
	name := info.Name
	if name == "" {
		name = info.Platform
	}
	if takes(info, "video") && len(clips) > 0 {
		src := byAspect(clips, info.Aspects)
		if src == nil {
			return choice{Problem: fmt.Sprintf("None of the attached clips is a size %s takes (%s). Attach a clip in one of those sizes, or choose a clip by hand.", name, strings.Join(info.Aspects, ", "))}, nil
		}
		if r, err := s.renderOf(ctx, post.ID, *src); err != nil {
			return choice{}, err
		} else if r != nil {
			return choice{Asset: r, Render: true, Source: src}, nil
		}
		out := *src
		return choice{Asset: &out, Source: src, Problem: silentProblem(out)}, nil
	}
	if takes(info, "image") && len(clips) == 0 && len(images) > 0 {
		img := byAspect(images, info.Aspects)
		if img == nil {
			first := images[0]
			img = &first
		}
		return choice{Asset: img}, nil
	}
	if info.NeedsMedia {
		what := "a video"
		switch {
		case takes(info, "video") && takes(info, "image"):
			what = "a video or a picture"
		case takes(info, "image"):
			what = "a picture"
		}
		if len(clips) > 0 && !takes(info, "video") {
			return choice{Problem: fmt.Sprintf("%s takes only pictures and this post has a video. Attach a picture, or remove the %s text.", name, name)}, nil
		}
		return choice{Problem: fmt.Sprintf("%s needs %s and this post has none attached. Attach one, then publish.", name, what)}, nil
	}
	return choice{}, nil
}

func silentProblem(a contract.Asset) string {
	if a.HasAudio {
		return ""
	}
	return fmt.Sprintf("The clip %s has no voice-over yet, so it would go out silent. Render it first if it should have sound.", a.Name)
}

func byAspect(list []contract.Asset, aspects []string) *contract.Asset {
	if len(list) == 0 {
		return nil
	}
	if len(aspects) == 0 {
		a := list[0]
		return &a
	}
	for _, want := range aspects {
		for _, a := range list {
			if a.Aspect == want {
				out := a
				return &out
			}
		}
	}
	return nil
}

func renderName(src contract.Asset) string {
	stem := strings.TrimSuffix(src.Name, path.Ext(src.Name))
	return stem + "-vo.mp4"
}

func (s *Service) renderOf(ctx context.Context, postID string, src contract.Asset) (*contract.Asset, error) {
	media := s.d.Services.Media
	if media == nil {
		return nil, nil
	}
	if rd := s.d.Services.Rendering; rd != nil && postID != "" {
		list, err := rd.Renders(ctx, postID)
		if err != nil {
			return nil, err
		}
		var best *contract.Render
		for i := range list {
			r := list[i]
			if r.SourceAssetID != src.ID || r.Status != "ready" || r.OutputAssetID == "" {
				continue
			}
			if best == nil || r.FinishedAt > best.FinishedAt {
				best = &r
			}
		}
		if best != nil {
			a, err := media.Get(ctx, best.OutputAssetID)
			if err == nil && a.Source == "render" {
				return &a, nil
			}
		}
		return nil, nil
	}
	a, found, err := media.FindByName(ctx, renderName(src))
	if err != nil || !found || a.Source != "render" {
		return nil, err
	}
	return &a, nil
}
