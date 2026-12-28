package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type mediaFile struct {
	path, name, role string
}

type postPlan struct {
	series, folder, title, caption, appID, appName string
	ident                                          string
	files                                          []mediaFile
}

var appSeries = map[string]bool{"11-app-spotlights": true, "12-app-shorts": true}

func junk(name string) bool {
	return name == ".DS_Store" || name == "__MACOSX" || strings.HasPrefix(name, "._")
}

func appIDFor(folder string) string {
	return strings.ReplaceAll(strings.ToLower(folder), ".", "")
}

func collect(dir string, r *run) []mediaFile {
	entries, err := os.ReadDir(dir)
	if err != nil {
		r.skip("The folder %s could not be read.", dir)
		return nil
	}
	var out []mediaFile
	for _, e := range entries {
		if junk(e.Name()) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			out = append(out, collect(full, r)...)
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".mp4":
			out = append(out, mediaFile{full, e.Name(), "clip"})
		case ".png", ".jpg", ".jpeg":
			role := "still"
			if strings.Contains(strings.ToLower(e.Name()), "cover") || strings.EqualFold(filepath.Base(dir), "covers") {
				role = "cover"
			}
			out = append(out, mediaFile{full, e.Name(), role})
		default:
			if e.Name() != "caption.txt" && e.Name() != "captions.md" {
				r.skip("%s: this kind of file is not imported.", full)
			}
		}
	}
	return out
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func appNameFrom(headline, folder string) string {
	name := headline
	if i := strings.Index(name, ". "); i > 0 {
		name = name[:i]
	}
	name = strings.TrimSuffix(strings.TrimSpace(name), ".")
	if strings.HasPrefix(strings.ToLower(name), "form") && !strings.Contains(name, " ") {
		return name
	}
	return folder
}

func readCaption(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "caption.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

var fenceRe = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")

func portalPlans(dir, series string, files []mediaFile, r *run) []postPlan {
	data, _ := os.ReadFile(filepath.Join(dir, "captions.md"))
	text := string(data)
	base := series
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "# ") {
			base = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[2:]), " clips"))
			break
		}
	}
	groups := map[string][]mediaFile{}
	var covers []mediaFile
	for _, f := range files {
		if f.role == "cover" {
			covers = append(covers, f)
			continue
		}
		key := strings.SplitN(strings.TrimSuffix(f.name, filepath.Ext(f.name)), "-", 2)[0]
		groups[key] = append(groups[key], f)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == "story" || keys[j] == "story" {
			return keys[i] == "story"
		}
		return keys[i] < keys[j]
	})
	var plans []postPlan
	for _, key := range keys {
		caption := ""
		sections := strings.Split(text, "\n### ")
		for _, sec := range sections[1:] {
			head := strings.SplitN(sec, "\n", 2)[0]
			if strings.HasPrefix(head, "X,") && strings.Contains(head, "-"+key+"-") {
				if m := fenceRe.FindStringSubmatch(sec); m != nil {
					caption = strings.TrimSpace(m[1])
				}
				break
			}
		}
		if caption == "" {
			r.warn("%s: captions.md has no X caption for the %s clips, so that post has no caption.", series, key)
		}
		plans = append(plans, postPlan{
			series: series, folder: series, title: base + " " + key, caption: caption,
			files: append(append([]mediaFile(nil), groups[key]...), covers...),
		})
	}
	return plans
}

func plansFor(dir string, r *run) ([]postPlan, error) {
	top, err := os.ReadDir(dir)
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, "cannot_read", "the server cannot read the folder "+dir+". Check the path.")
	}
	var plans []postPlan
	for _, e := range top {
		if junk(e.Name()) {
			continue
		}
		if !e.IsDir() {
			r.skip("%s: a loose file at the top level is not imported.", filepath.Join(dir, e.Name()))
			continue
		}
		series := e.Name()
		sdir := filepath.Join(dir, series)
		if appSeries[series] {
			kids, _ := os.ReadDir(sdir)
			for _, k := range kids {
				if junk(k.Name()) || !k.IsDir() {
					continue
				}
				kdir := filepath.Join(sdir, k.Name())
				caption := readCaption(kdir)
				head := firstLine(caption)
				plan := postPlan{series: series, folder: k.Name(), ident: series + "/" + k.Name(), caption: caption, title: head, appID: appIDFor(k.Name()), files: collect(kdir, r)}
				plan.appName = appNameFrom(head, k.Name())
				plans = append(plans, plan)
			}
			continue
		}
		files := collect(sdir, r)
		if _, err := os.Stat(filepath.Join(sdir, "captions.md")); err == nil {
			plans = append(plans, portalPlans(sdir, series, files, r)...)
			continue
		}
		caption := readCaption(sdir)
		if caption == "" {
			r.warn("%s has no caption.txt, so its post has no caption.", series)
		}
		plans = append(plans, postPlan{series: series, folder: series, ident: series, caption: caption, title: firstLine(caption), files: files})
	}
	return plans, nil
}

func (s *Service) SocialFolder(ctx context.Context, dir string) (contract.ImportReport, error) {
	r := newRun()
	plans, err := plansFor(strings.TrimSpace(dir), r)
	if err != nil {
		return r.ImportReport, err
	}
	book, err := s.loadApps(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	seen, err := s.loadSeen(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	apps := map[string]bool{}
	titles := map[string]bool{}
	for _, plan := range plans {
		if plan.title == "" {
			plan.title = plan.folder
		}
		if titles[plan.series+"\x00"+plan.title] {
			plan.title += " (" + plan.folder + ")"
		}
		titles[plan.series+"\x00"+plan.title] = true
		if plan.appID != "" {
			if err := s.upsertApp(ctx, book, plan.appID, plan.appName, "", false); err != nil {
				return r.ImportReport, err
			}
			if !apps[plan.appID] {
				apps[plan.appID] = true
				r.Apps++
			}
		}
		post, err := s.savePost(ctx, plan, seen, r)
		if err != nil {
			return r.ImportReport, err
		}
		r.Posts++
		have := map[string]bool{}
		for _, a := range post.Assets {
			have[a.ID] = true
		}
		for i, f := range plan.files {
			asset, err := s.media().ImportFile(ctx, f.path, f.name, "import")
			if err != nil {
				r.skip("%s: could not be imported: %s", f.path, err.Error())
				continue
			}
			if !have[asset.ID] {
				if err := s.posts().AttachAsset(ctx, post.ID, asset.ID, f.role, i); err != nil {
					r.skip("%s: could not be attached to %q: %s", f.name, post.Title, err.Error())
					continue
				}
			}
			r.Assets++
		}
	}
	if err := s.saveSeen(ctx, seen); err != nil {
		return r.ImportReport, err
	}
	return r.ImportReport, nil
}

func asImported(p contract.Post, plan postPlan) bool {
	return p.Title == firstLine(p.Caption) || p.Title == plan.folder
}

func fileDigest(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) findByFolder(ctx context.Context, plan postPlan, seen *seenBook) (contract.Post, bool, error) {
	none := contract.Post{}
	claimed := map[string]bool{}
	for ident, id := range seen.Folders {
		if ident != plan.ident {
			claimed[id] = true
		}
	}
	f := contract.PostFilter{Series: plan.series, AppID: plan.appID, Limit: 200}
	var open []contract.Post
	for {
		list, err := s.posts().List(ctx, f)
		if err != nil {
			return none, false, err
		}
		for _, p := range list {
			if p.Series == plan.series && !claimed[p.ID] {
				open = append(open, p)
			}
		}
		if len(list) < f.Limit {
			break
		}
		f.After = list[len(list)-1].ID
	}
	if len(open) == 0 {
		return none, false, nil
	}
	mine := map[string]bool{}
	for _, f := range plan.files {
		if sum := fileDigest(f.path); sum != "" {
			mine[sum] = true
		}
	}
	var holding []contract.Post
	for _, p := range open {
		full, err := s.posts().Get(ctx, p.ID)
		if err != nil {
			return none, false, err
		}
		for _, a := range full.Assets {
			if mine[a.SHA256] {
				holding = append(holding, full)
				break
			}
		}
	}
	switch {
	case len(holding) == 1:
		return holding[0], true, nil
	case len(holding) == 0 && len(open) == 1 && asImported(open[0], plan):
		return open[0], true, nil
	}
	return none, false, nil
}

func (s *Service) savePost(ctx context.Context, plan postPlan, seen *seenBook, r *run) (contract.Post, error) {
	var found contract.Post
	var ok bool
	var err error
	if id := seen.Folders[plan.ident]; plan.ident != "" && id != "" {
		if p, gerr := s.posts().Get(ctx, id); gerr == nil && p.Series == plan.series {
			found, ok = p, true
		}
	}
	if !ok {
		found, ok, err = s.findPost(ctx, plan.series, plan.title)
		if err != nil {
			return found, err
		}
	}
	if !ok && plan.ident != "" {
		found, ok, err = s.findByFolder(ctx, plan, seen)
		if err != nil {
			return found, err
		}
	}
	if !ok {
		made, err := s.posts().Create(ctx, contract.Post{AppID: plan.appID, Series: plan.series, Title: plan.title, Caption: plan.caption, Status: "draft"})
		if err == nil {
			seen.Posts[made.ID] = seenPost{Caption: digest(plan.caption), Title: digest(plan.title)}
			if plan.ident != "" {
				seen.Folders[plan.ident] = made.ID
			}
		}
		return made, err
	}
	if plan.ident != "" {
		seen.Folders[plan.ident] = found.ID
	}
	full, err := s.posts().Get(ctx, found.ID)
	if err != nil {
		return found, err
	}
	patch := contract.PostPatch{Rev: full.Rev}
	changed := false
	was, recorded := seen.Posts[full.ID]
	if !recorded && full.Rev == 1 && asImported(full, plan) {
		was = seenPost{Caption: digest(full.Caption), Title: digest(full.Title)}
	}
	switch {
	case full.Caption == plan.caption:
		was.Caption = digest(plan.caption)
	case full.Caption == "" || was.Caption == digest(full.Caption):
		patch.Caption = &plan.caption
		was.Caption = digest(plan.caption)
		changed = true
	default:
		r.skip("%q: the caption here is not the one last imported, so the file did not replace it. Delete the post here and import again to take the file's caption.", full.Title)
	}
	switch {
	case full.Title == plan.title:
		was.Title = digest(plan.title)
	case was.Title == digest(full.Title):
		patch.Title = &plan.title
		was.Title = digest(plan.title)
		changed = true
	case was.Title != digest(plan.title):
		r.skip("%q keeps its title, which is not the one last imported, so the file did not rename it.", full.Title)
	}
	if plan.appID != "" && full.AppID != plan.appID {
		patch.AppID = &plan.appID
		changed = true
	}
	if !changed {
		seen.Posts[full.ID] = was
		return full, nil
	}
	if _, err := s.posts().Update(ctx, full.ID, patch); err != nil {
		return full, err
	}
	seen.Posts[full.ID] = was
	return s.posts().Get(ctx, full.ID)
}
