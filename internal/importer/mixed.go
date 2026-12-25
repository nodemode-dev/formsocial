package importer

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const settingSocialMixed = "import.social.mixed"

type MixedPost struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type Mixed struct {
	AssetID string      `json:"asset_id"`
	Name    string      `json:"name"`
	Folder  string      `json:"folder"`
	Posts   []MixedPost `json:"posts"`
	path    string
	role    string
	at      int
}

func (s *Service) findMixed(ctx context.Context) ([]Mixed, bool, error) {
	sources, err := s.Sources(ctx)
	if err != nil {
		return nil, false, err
	}
	seen, err := s.loadSeen(ctx)
	if err != nil {
		return nil, false, err
	}
	out, complete := []Mixed{}, true
	checked := map[string]bool{}
	for _, src := range sources {
		if src.Kind != kindFolder {
			continue
		}
		plans, err := plansFor(src.Path, newRun())
		if src.Missing || err != nil {
			complete = false
			continue
		}
		for _, plan := range plans {
			if plan.title == "" {
				plan.title = plan.folder
			}
			found, ok, err := s.postFor(ctx, plan, seen)
			if err != nil {
				return nil, false, err
			}
			if !ok {
				continue
			}
			post, err := s.posts().Get(ctx, found.ID)
			if err != nil {
				return nil, false, err
			}
			for at, a := range post.Assets {
				path, same := "", false
				for _, f := range plan.files {
					if f.name != a.Name {
						continue
					}
					if fileDigest(f.path) == a.SHA256 {
						same = true
						break
					}
					path = f.path
				}
				if same {
					checked[post.ID+" "+a.ID] = true
					continue
				}
				if path == "" {
					continue
				}
				checked[post.ID+" "+a.ID] = true
				folder := plan.ident
				if folder == "" {
					folder = plan.series
				}
				out = append(out, Mixed{AssetID: a.ID, Name: a.Name, Folder: folder, Posts: []MixedPost{{post.ID, post.Title}}, path: path, role: a.Role, at: at})
			}
		}
	}
	shared, err := s.sharedFiles(ctx, checked)
	if err != nil {
		return nil, false, err
	}
	return append(out, shared...), complete, nil
}

func (s *Service) postFor(ctx context.Context, plan postPlan, seen *seenBook) (contract.Post, bool, error) {
	if id := seen.Folders[plan.ident]; plan.ident != "" && id != "" {
		if p, err := s.posts().Get(ctx, id); err == nil && p.Series == plan.series {
			return p, true, nil
		}
	}
	if plan.appID == "" {
		found, ok, err := s.findPost(ctx, plan.series, plan.title)
		if ok || err != nil || plan.ident == "" {
			return found, ok, err
		}
		return s.findByFolder(ctx, plan, seen)
	}
	return s.findByFolder(ctx, plan, seen)
}

func (s *Service) sharedFiles(ctx context.Context, checked map[string]bool) ([]Mixed, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT a.id, a.name, p.id, p.title, p.series || char(0) || COALESCE(p.app_id, '')
		FROM post_assets pa JOIN assets a ON a.id = pa.asset_id JOIN posts p ON p.id = pa.post_id
		WHERE a.source = 'import' AND a.id IN (SELECT asset_id FROM post_assets GROUP BY asset_id HAVING COUNT(*) > 1)
		ORDER BY a.name, a.id, p.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var order []string
	names := map[string]string{}
	posts := map[string][]MixedPost{}
	groups := map[string]map[string]bool{}
	open := map[string]bool{}
	for rows.Next() {
		var asset, name, id, title, group string
		if err := rows.Scan(&asset, &name, &id, &title, &group); err != nil {
			return nil, err
		}
		if groups[asset] == nil {
			groups[asset] = map[string]bool{}
			order = append(order, asset)
			names[asset] = name
		}
		groups[asset][group] = true
		posts[asset] = append(posts[asset], MixedPost{id, title})
		if !checked[id+" "+asset] {
			open[asset] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []Mixed{}
	for _, asset := range order {
		if len(groups[asset]) > 1 && open[asset] {
			out = append(out, Mixed{AssetID: asset, Name: names[asset], Posts: posts[asset]})
		}
	}
	return out, nil
}

func (s *Service) Mixed(ctx context.Context) ([]Mixed, error) {
	st := s.d.Services.Settings
	if st == nil {
		return []Mixed{}, nil
	}
	if v, err := st.Get(ctx, settingSocialMixed); err != nil || strings.TrimSpace(v) != "" {
		return []Mixed{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, complete, err := s.findMixed(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 && complete {
		return list, st.Set(ctx, settingSocialMixed, "done")
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Folder > list[j].Folder })
	return list, nil
}

func (s *Service) MixedSeen(ctx context.Context) error {
	st := s.d.Services.Settings
	if st == nil {
		return nil
	}
	return st.Set(ctx, settingSocialMixed, "done")
}

func (s *Service) FixMixed(ctx context.Context, postID, assetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, _, err := s.findMixed(ctx)
	if err != nil {
		return err
	}
	for _, m := range list {
		if m.path == "" || m.AssetID != assetID || m.Posts[0].ID != postID {
			continue
		}
		right, err := s.media().ImportFile(ctx, m.path, m.Name, "import")
		if err != nil {
			return err
		}
		post, err := s.posts().Get(ctx, postID)
		if err != nil {
			return err
		}
		attached := false
		for _, a := range post.Assets {
			attached = attached || a.ID == right.ID
		}
		if !attached {
			if err := s.posts().AttachAsset(ctx, postID, right.ID, m.role, m.at); err != nil {
				return err
			}
		}
		return s.posts().DetachAsset(ctx, postID, assetID)
	}
	return httpx.Fail(http.StatusConflict, "not_mixed", "That post no longer holds the other file, or its folder cannot be read.")
}
