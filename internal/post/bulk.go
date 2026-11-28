package post

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type seriesCount struct {
	Series string `json:"series"`
	Count  int    `json:"count"`
}

type summary struct {
	Total         int            `json:"total"`
	Statuses      map[string]int `json:"statuses"`
	Series        []seriesCount  `json:"series"`
	WithoutSeries int            `json:"without_series"`
}

func parseWith(v string) (variants, assets bool, err error) {
	for _, part := range strings.Split(v, ",") {
		switch strings.TrimSpace(part) {
		case "":
		case "variants":
			variants = true
		case "assets":
			assets = true
		default:
			return false, false, httpx.Fail(http.StatusBadRequest, "bad_with", "The with list can name variants, assets or both, for example with=variants,assets.")
		}
	}
	return variants, assets, nil
}

func placeholders(list []contract.Post) (string, []any) {
	marks := make([]string, len(list))
	args := make([]any, len(list))
	for i, p := range list {
		marks[i] = "?"
		args[i] = p.ID
	}
	return strings.Join(marks, ", "), args
}

func (s *Service) fillParts(ctx context.Context, list []contract.Post, variants, assets bool) error {
	if len(list) == 0 || (!variants && !assets) {
		return nil
	}
	at := make(map[string]int, len(list))
	for i, p := range list {
		at[p.ID] = i
	}
	in, args := placeholders(list)
	if variants {
		for i := range list {
			list[i].Variants = []contract.Variant{}
		}
		rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT `+variantColumns+` FROM post_variants WHERE post_id IN (`+in+`) ORDER BY post_id, position, platform, label, id`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			v, err := scanVariant(rows)
			if err != nil {
				rows.Close()
				return err
			}
			list[at[v.PostID]].Variants = append(list[at[v.PostID]].Variants, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	if !assets {
		return nil
	}
	for i := range list {
		list[i].Assets = []contract.Asset{}
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT pa.post_id, a.id, a.kind, a.name, a.mime, a.bytes, a.sha256, a.width, a.height, a.aspect, a.duration_ms, a.fps, a.vcodec, a.acodec, a.has_audio, a.source, a.created_at, pa.role
		FROM post_assets pa JOIN assets a ON a.id = pa.asset_id WHERE pa.post_id IN (`+in+`) ORDER BY pa.post_id, pa.position, a.name, a.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var postID string
		var a contract.Asset
		var audio int
		if err := rows.Scan(&postID, &a.ID, &a.Kind, &a.Name, &a.Mime, &a.Bytes, &a.SHA256, &a.Width, &a.Height, &a.Aspect, &a.DurationMS, &a.FPS, &a.VCodec, &a.ACodec, &audio, &a.Source, &a.CreatedAt, &a.Role); err != nil {
			return err
		}
		a.HasAudio = audio != 0
		list[at[postID]].Assets = append(list[at[postID]].Assets, a)
	}
	return rows.Err()
}

func (s *Service) summary(ctx context.Context) (summary, error) {
	out := summary{Statuses: map[string]int{}, Series: []seriesCount{}}
	for st := range nextStates {
		out.Statuses[st] = 0
	}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT status, series, COUNT(*) FROM posts GROUP BY status, series`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	bySeries := map[string]int{}
	for rows.Next() {
		var st, series string
		var n int
		if err := rows.Scan(&st, &series, &n); err != nil {
			return out, err
		}
		out.Total += n
		out.Statuses[st] += n
		if strings.TrimSpace(series) == "" {
			out.WithoutSeries += n
			continue
		}
		bySeries[series] += n
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for name, n := range bySeries {
		out.Series = append(out.Series, seriesCount{Series: name, Count: n})
	}
	sort.Slice(out.Series, func(i, j int) bool { return out.Series[i].Series < out.Series[j].Series })
	return out, nil
}
