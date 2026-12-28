package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type renderIn struct {
	PostID        string `json:"post_id"`
	SourceAssetID string `json:"source_asset_id"`
}

func (s *Service) renderPost(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in postArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	jobs, err := svc.RenderPost(ctx, in.PostID)
	if err != nil {
		return nil, "", err
	}
	if err := s.reviewAgain(ctx, in.PostID); err != nil {
		return nil, "", err
	}
	ids := make([]string, 0, len(jobs))
	for _, j := range jobs {
		ids = append(ids, j.ID)
	}
	line := "Started " + plural(len(jobs), "render job", "render jobs") + "."
	if len(ids) > 0 {
		line += " Call job_wait with each job id: " + strings.Join(ids, ", ") + "."
	}
	return map[string]any{"jobs": orEmpty(jobs)}, line, nil
}

func (s *Service) renderAsset(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in renderIn
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("the source video's asset id", in.SourceAssetID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	j, err := svc.RenderAsset(ctx, in.PostID, in.SourceAssetID)
	if err != nil {
		return nil, "", err
	}
	if err := s.reviewAgain(ctx, in.PostID); err != nil {
		return nil, "", err
	}
	return map[string]any{"job": j}, jobLine(j), nil
}

func (s *Service) reviewAgain(ctx context.Context, postID string) error {
	posts, err := s.posts()
	if err != nil {
		return err
	}
	return posts.ReviewAgain(ctx, postID)
}

func (s *Service) fmcExport(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in renderIn
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the post id", in.PostID); err != nil {
		return nil, "", err
	}
	if err := need("the source video's asset id", in.SourceAssetID); err != nil {
		return nil, "", err
	}
	svc, err := s.rendering()
	if err != nil {
		return nil, "", err
	}
	path, err := svc.ExportFMC(ctx, in.PostID, in.SourceAssetID)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"path": path}, "Wrote the FormCut project to " + path + ".", nil
}

func (s *Service) importer3(which string) Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, string, error) {
		var in struct {
			Path string `json:"path"`
		}
		if err := decode(raw, &in); err != nil {
			return nil, "", err
		}
		if err := need("the path", in.Path); err != nil {
			return nil, "", err
		}
		svc, err := s.importer()
		if err != nil {
			return nil, "", err
		}
		var rep contract.ImportReport
		switch which {
		case "vo":
			rep, err = svc.VOScripts(ctx, in.Path)
		case "folder":
			rep, err = svc.SocialFolder(ctx, in.Path)
		default:
			rep, err = svc.PostKit(ctx, in.Path)
		}
		if err != nil {
			return nil, "", err
		}
		rep.Skipped, rep.Warnings = orEmpty(rep.Skipped), orEmpty(rep.Warnings)
		return rep, fmt.Sprintf("Imported %s, %s, %s, %s, %s and %s; skipped %d, %s.",
			plural(rep.Apps, "app", "apps"), plural(rep.Posts, "post", "posts"), plural(rep.Variants, "variant", "variants"),
			plural(rep.Assets, "asset", "assets"), plural(rep.Scripts, "script", "scripts"), plural(rep.Beats, "beat", "beats"),
			len(rep.Skipped), plural(len(rep.Warnings), "warning", "warnings")), nil
	}
}
