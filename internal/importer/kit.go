package importer

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type scanner struct {
	s string
	i int
}

func (p *scanner) fail(msg string) error {
	line := 1 + strings.Count(p.s[:p.i], "\n")
	return fmt.Errorf("%s (near line %d of the list)", msg, line)
}

func (p *scanner) skip() {
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.i++
		case strings.HasPrefix(p.s[p.i:], "//"):
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case strings.HasPrefix(p.s[p.i:], "/*"):
			end := strings.Index(p.s[p.i+2:], "*/")
			if end < 0 {
				p.i = len(p.s)
				return
			}
			p.i += end + 4
		default:
			return
		}
	}
}

func (p *scanner) value() (any, error) {
	p.skip()
	if p.i >= len(p.s) {
		return nil, p.fail("the list ends too soon")
	}
	switch c := p.s[p.i]; c {
	case '[':
		return p.array()
	case '{':
		return p.object()
	case '"', '\'', '`':
		return p.str()
	default:
		start := p.i
		for p.i < len(p.s) && !strings.ContainsRune(",]}: \t\r\n", rune(p.s[p.i])) {
			p.i++
		}
		if start == p.i {
			return nil, p.fail("found a character that is not part of a value")
		}
		return p.s[start:p.i], nil
	}
}

func (p *scanner) array() (any, error) {
	p.i++
	out := []any{}
	for {
		p.skip()
		if p.i >= len(p.s) {
			return nil, p.fail("an array is not closed")
		}
		if p.s[p.i] == ']' {
			p.i++
			return out, nil
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.skip()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		}
	}
}

func (p *scanner) object() (any, error) {
	p.i++
	out := map[string]any{}
	for {
		p.skip()
		if p.i >= len(p.s) {
			return nil, p.fail("an object is not closed")
		}
		if p.s[p.i] == '}' {
			p.i++
			return out, nil
		}
		k, err := p.value()
		if err != nil {
			return nil, err
		}
		key, ok := k.(string)
		if !ok {
			return nil, p.fail("an object key is not text")
		}
		p.skip()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.fail("an object key has no colon after it")
		}
		p.i++
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out[key] = v
		p.skip()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		}
	}
}

var simpleEscapes = map[byte]string{'n': "\n", 't': "\t", 'r': "\r", 'b': "\b", 'f': "\f", 'v': "\v", '0': "\x00"}

func (p *scanner) str() (any, error) {
	quote := p.s[p.i]
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == quote:
			p.i++
			return b.String(), nil
		case c == '\\' && p.i+1 < len(p.s):
			n := p.s[p.i+1]
			p.i += 2
			if rep, ok := simpleEscapes[n]; ok {
				b.WriteString(rep)
			} else if n == 'u' || n == 'x' {
				width := 4
				if n == 'x' {
					width = 2
				}
				if p.i+width > len(p.s) {
					return nil, p.fail("a text escape is cut short")
				}
				code, err := strconv.ParseUint(p.s[p.i:p.i+width], 16, 32)
				if err != nil {
					return nil, p.fail("a text escape is not valid")
				}
				b.WriteRune(rune(code))
				p.i += width
			} else if n == '\n' {
				continue
			} else {
				b.WriteByte(n)
			}
		case quote == '`' && c == '$' && p.i+1 < len(p.s) && p.s[p.i+1] == '{':
			return nil, p.fail("a backtick text holds a ${...} part, which is code and is not read")
		case c == '\n' && quote != '`':
			return nil, p.fail("a quoted text runs past the end of its line")
		default:
			r, size := utf8.DecodeRuneInString(p.s[p.i:])
			b.WriteRune(r)
			p.i += size
		}
	}
	return nil, p.fail("a text is not closed")
}

type kitPost struct{ label, text string }

type kitApp struct {
	id, name, cat, url string
	posts              []kitPost
}

func parseKit(text string, r *run) ([]kitApp, error) {
	marker := regexp.MustCompile(`var\s+APPS\s*=\s*\[`).FindStringIndex(text)
	if marker == nil {
		return nil, httpx.Fail(http.StatusBadRequest, "no_apps", "this file has no `var APPS = [` list, so there is nothing to import")
	}
	p := &scanner{s: text, i: marker[1] - 1}
	v, err := p.value()
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, "bad_kit", "the APPS list could not be read: "+err.Error())
	}
	list, _ := v.([]any)
	var apps []kitApp
	for n, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			r.skip("Kit entry %d is not an app object.", n+1)
			continue
		}
		app := kitApp{}
		app.id, _ = obj["id"].(string)
		app.name, _ = obj["name"].(string)
		app.cat, _ = obj["cat"].(string)
		app.url, _ = obj["url"].(string)
		if app.id == "" {
			r.skip("Kit entry %d has no id.", n+1)
			continue
		}
		if app.name == "" {
			app.name = app.id
			r.warn("Kit app %s has no name, so its id is used.", app.id)
		}
		posts, _ := obj["p"].([]any)
		for k, raw := range posts {
			pair, _ := raw.([]any)
			label, ok1 := "", false
			body, ok2 := "", false
			if len(pair) >= 2 {
				label, ok1 = pair[0].(string)
				body, ok2 = pair[1].(string)
			}
			if !ok1 || !ok2 {
				r.skip("Kit app %s, post %d is not a label and a text.", app.id, k+1)
				continue
			}
			app.posts = append(app.posts, kitPost{label: label, text: body})
		}
		apps = append(apps, app)
	}
	return apps, nil
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

func kitBody(app, label, text string, r *run) (body string, hadURL bool) {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !strings.Contains(line, "{url}") {
			kept = append(kept, line)
			continue
		}
		hadURL = true
		if rest := strings.TrimSpace(strings.ReplaceAll(line, "{url}", "")); rest != "" {
			r.warn("Kit app %s, post %q: the {url} line also holds text, so only the {url} part was removed.", app, label)
			kept = append(kept, rest)
		}
	}
	body = strings.TrimSpace(blankRuns.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
	return body, hadURL
}

func (s *Service) PostKit(ctx context.Context, htmlPath string) (contract.ImportReport, error) {
	r := newRun()
	text, err := readText(htmlPath)
	if err != nil {
		return r.ImportReport, err
	}
	apps, err := parseKit(text, r)
	if err != nil {
		return r.ImportReport, err
	}
	book, err := s.loadApps(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	for _, app := range apps {
		if err := s.upsertApp(ctx, book, app.id, app.name, app.cat, true); err != nil {
			return r.ImportReport, err
		}
		r.Apps++
		post, err := s.kitPostFor(ctx, app, r)
		if err != nil {
			return r.ImportReport, err
		}
		r.Posts++
		used := map[string]bool{}
		for i, kp := range app.posts {
			body, hadURL := kitBody(app.id, kp.label, kp.text, r)
			v := contract.Variant{PostID: post.ID, Platform: "x", Label: kp.label, Body: body, Status: "draft", Position: i}
			if hadURL && strings.TrimSpace(app.url) != "" {
				v.Link = strings.TrimSpace(app.url)
			} else if hadURL {
				r.warn("Kit app %s, post %q has a {url} but the app has no url in the kit, so it has no link.", app.id, kp.label)
			} else {
				r.warn("Kit app %s, post %q has no {url}, so it has no link.", app.id, kp.label)
			}
			for _, old := range post.Variants {
				if old.Platform == "x" && old.Label == kp.label && !used[old.ID] {
					used[old.ID] = true
					v.ID, v.Rev, v.Status, v.AssetID, v.RemoteID, v.RemoteURL, v.PublishedAt = old.ID, old.Rev, old.Status, old.AssetID, old.RemoteID, old.RemoteURL, old.PublishedAt
					if old.Status == "published" {
						if old.Body != v.Body || old.Link != v.Link {
							r.warn("Kit app %s, post %q is already published, so the kit's new wording was not applied to it.", app.id, kp.label)
						}
						v.Body, v.Link = old.Body, old.Link
					}
					break
				}
			}
			if _, err := s.posts().SaveVariant(ctx, v); err != nil {
				r.skip("Kit app %s, post %q was not saved: %s", app.id, kp.label, err.Error())
				continue
			}
			r.Variants++
		}
	}
	return r.ImportReport, nil
}

func (s *Service) kitPostFor(ctx context.Context, app kitApp, r *run) (contract.Post, error) {
	list, err := s.posts().List(ctx, contract.PostFilter{Series: "12-app-shorts", AppID: app.id, Limit: 50})
	if err != nil {
		return contract.Post{}, err
	}
	for _, p := range list {
		if p.Series == "12-app-shorts" && p.AppID == app.id {
			return s.posts().Get(ctx, p.ID)
		}
	}
	r.warn("Kit app %s has no 12-app-shorts post, so its posts went into a new post in the series x-post-kit.", app.id)
	found, ok, err := s.findPost(ctx, "x-post-kit", app.name)
	if err != nil {
		return found, err
	}
	if ok {
		return s.posts().Get(ctx, found.ID)
	}
	return s.posts().Create(ctx, contract.Post{AppID: app.id, Series: "x-post-kit", Title: app.name, Status: "draft"})
}
