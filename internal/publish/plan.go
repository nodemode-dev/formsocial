package publish

import (
	"context"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type planAsset struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Aspect        string `json:"aspect"`
	IsRender      bool   `json:"is_render"`
	HasAudio      bool   `json:"has_audio"`
	SourceAssetID string `json:"source_asset_id"`
}

type planItem struct {
	VariantID     string                  `json:"variant_id"`
	Platform      string                  `json:"platform"`
	Label         string                  `json:"label"`
	Status        string                  `json:"status"`
	Connector     *contract.ConnectorInfo `json:"connector"`
	ConnectorName string                  `json:"connector_name"`
	Account       *contract.Account       `json:"account"`
	AccountNote   string                  `json:"account_note"`
	Asset         *planAsset              `json:"asset"`
	AssetNote     string                  `json:"asset_note"`
	Count         int                     `json:"count"`
	Limit         int                     `json:"limit"`
	Ready         bool                    `json:"ready"`
	Problems      []string                `json:"problems"`
}

type plan struct {
	PostID     string     `json:"post_id"`
	PostStatus string     `json:"post_status"`
	DryRun     bool       `json:"dry_run"`
	PublicURL  bool       `json:"public_url"`
	Variants   []planItem `json:"variants"`
}

func (s *Service) Plan(ctx context.Context, postID string) (any, error) {
	posts, _, err := s.services()
	if err != nil {
		return nil, err
	}
	post, err := posts.Get(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := plan{PostID: post.ID, PostStatus: post.Status, DryRun: s.setting(ctx, contract.SettingPublishDryRun) == "on", Variants: []planItem{}}
	if l := s.d.Services.Links; l != nil {
		out.PublicURL = l.Available()
	}
	for _, v := range post.Variants {
		p, err := s.prepare(ctx, post, v, contract.PublishOptions{})
		if err != nil {
			return nil, err
		}
		it := planItem{VariantID: v.ID, Platform: v.Platform, Label: v.Label, Status: v.Status, ConnectorName: "no connector", Account: p.Account, AccountNote: p.AccountWhy, Count: p.Count, Limit: p.Limit, Problems: []string{}}
		if p.Conn != nil {
			info := describe(p.Conn)
			it.Connector = &info
			it.ConnectorName = info.Name
		}
		if a := p.Choice.Asset; a != nil {
			pa := &planAsset{ID: a.ID, Name: a.Name, Kind: a.Kind, Aspect: a.Aspect, IsRender: p.Choice.Render || a.Source == "render", HasAudio: a.HasAudio}
			if p.Choice.Source != nil {
				pa.SourceAssetID = p.Choice.Source.ID
			}
			it.Asset = pa
			switch {
			case pa.IsRender:
				it.AssetNote = "The newest finished render of " + sourceName(p.Choice) + ", with the voice-over."
			case v.AssetID != "":
				it.AssetNote = "The file chosen for this platform text."
			case a.Kind == "image":
				it.AssetNote = "A picture attached to the post."
			default:
				it.AssetNote = "The attached clip as it is, without a render."
			}
		} else if p.Conn != nil && len(p.Info.Media) == 0 {
			it.AssetNote = "This platform takes text only."
		} else if p.Conn != nil {
			it.AssetNote = "No file will be sent."
		}
		for _, is := range p.Issues {
			it.Problems = append(it.Problems, is.message)
		}
		if p.Choice.Problem != "" && !hasText(it.Problems, p.Choice.Problem) {
			it.Problems = append(it.Problems, p.Choice.Problem)
		}
		if v.Status == "draft" {
			it.Problems = append(it.Problems, "This text is still a draft. Mark it ready and it goes out when the post is published; one text can also be published by itself.")
		}
		it.Ready = len(p.Issues) == 0 && v.Status == "ready"
		out.Variants = append(out.Variants, it)
	}
	return out, nil
}

func sourceName(c choice) string {
	if c.Source != nil {
		return c.Source.Name
	}
	return "the clip"
}

func hasText(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
