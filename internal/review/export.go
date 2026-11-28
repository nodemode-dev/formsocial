package review

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const na = "not available"

type exportData struct {
	scripts []contract.Script
	posts   map[string]contract.Post
}

func fence(text string) string {
	n := 3
	for strings.Contains(text, strings.Repeat("`", n)) {
		n++
	}
	f := strings.Repeat("`", n)
	return f + "\n" + strings.TrimRight(text, "\n") + "\n" + f + "\n"
}

func cell(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	return strings.ReplaceAll(s, "|", "/")
}

func secs(ms int64) string { return fmt.Sprintf("%.1f", float64(ms)/1000) }

func (s *Service) gather(ctx context.Context, postIDs []string) (exportData, error) {
	d := exportData{posts: map[string]contract.Post{}}
	if len(postIDs) == 0 {
		all, err := s.d.Services.Scripts.List(ctx)
		if err != nil {
			return d, err
		}
		d.scripts = all
	} else {
		seen := map[string]bool{}
		for _, id := range postIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			list, err := s.d.Services.Scripts.ForPost(ctx, id)
			if err != nil {
				return d, err
			}
			d.scripts = append(d.scripts, list...)
		}
	}
	sort.SliceStable(d.scripts, func(i, j int) bool {
		if d.scripts[i].Seq != d.scripts[j].Seq {
			return d.scripts[i].Seq < d.scripts[j].Seq
		}
		return d.scripts[i].Number < d.scripts[j].Number
	})
	for _, sc := range d.scripts {
		if _, ok := d.posts[sc.PostID]; ok {
			continue
		}
		p, err := s.d.Services.Posts.Get(ctx, sc.PostID)
		if err != nil {
			return d, err
		}
		d.posts[sc.PostID] = p
	}
	return d, nil
}

func anchor(i int) string { return fmt.Sprintf("script-%d", i+1) }

func (s *Service) ExportMarkdown(ctx context.Context, w io.Writer, postIDs []string) error {
	d, err := s.gather(ctx, postIDs)
	if err != nil {
		return err
	}
	var body strings.Builder
	clips := map[string]bool{}
	voiced, overrun, beatsTotal := 0, 0, 0
	for i, sc := range d.scripts {
		st := s.section(ctx, &body, i, sc, d.posts[sc.PostID], clips)
		voiced += st.voiced
		overrun += st.overrun
		beatsTotal += len(sc.Beats)
	}
	var out strings.Builder
	out.WriteString("# FormSocial voice-over review\n\n")
	if len(d.scripts) == 0 {
		out.WriteString("There are no scripts to review.\n")
		_, err := io.WriteString(w, out.String())
		return err
	}
	out.WriteString("## Contents\n\n")
	for i, sc := range d.scripts {
		fmt.Fprintf(&out, "%d. [%s](#%s)\n", i+1, heading(sc), anchor(i))
	}
	fmt.Fprintf(&out, "\nTotals: %d scripts · %d clips · %d of %d beats voiced · %d beats overrun\n\n---\n\n", len(d.scripts), len(clips), voiced, beatsTotal, overrun)
	out.WriteString(body.String())
	_, err = io.WriteString(w, out.String())
	return err
}

func heading(sc contract.Script) string {
	return fmt.Sprintf("%d · %s · %s", sc.Seq, sc.Number, sc.Title)
}

type stats struct{ voiced, overrun int }

func (s *Service) section(ctx context.Context, b *strings.Builder, i int, sc contract.Script, post contract.Post, clips map[string]bool) stats {
	var st stats
	fmt.Fprintf(b, "<a id=%q></a>\n\n## %s\n\n", anchor(i), heading(sc))
	fmt.Fprintf(b, "Status: %s · Script: %s\n\n", post.Status, sc.Status)

	b.WriteString("### Clips\n\n")
	n := 0
	for _, a := range post.Assets {
		if a.Kind != "video" {
			continue
		}
		n++
		clips[a.ID] = true
		fmt.Fprintf(b, "- %s · %dx%d · %s · %s s\n", a.Name, a.Width, a.Height, a.Aspect, secs(a.DurationMS))
	}
	if n == 0 {
		b.WriteString("No video is attached.\n")
	}
	b.WriteString("\n### Caption\n\n")
	if strings.TrimSpace(post.Caption) == "" {
		b.WriteString("No caption yet.\n")
	} else {
		b.WriteString(fence(post.Caption))
	}
	var xs []contract.Variant
	for _, v := range post.Variants {
		if v.Platform == "x" {
			xs = append(xs, v)
		}
	}
	if len(xs) > 0 {
		b.WriteString("\n### X variants\n\n")
		for _, v := range xs {
			label := v.Label
			if label == "" {
				label = "Variant"
			}
			fmt.Fprintf(b, "%s\n\n%s\n", label, fence(v.Body))
		}
	}
	b.WriteString("\n### Timed beats\n\n")
	if len(sc.Beats) == 0 {
		b.WriteString("This script has no beats.\n")
	} else {
		b.WriteString("| Time in s | On screen | VO line | Chosen take |\n| --- | --- | --- | --- |\n")
		for _, bt := range sc.Beats {
			take, voiced, over := s.takeText(ctx, bt)
			if voiced {
				st.voiced++
			}
			if over {
				st.overrun++
			}
			fmt.Fprintf(b, "| %s-%s | %s | %s | %s |\n", secs(bt.StartMS), secs(bt.EndMS), cell(bt.OnScreen), cell(bt.Line), take)
		}
	}
	b.WriteString("\n### Full read (copy this)\n\n")
	if strings.TrimSpace(sc.FullRead) == "" {
		b.WriteString("No full read yet.\n")
	} else {
		b.WriteString(fence(sc.FullRead))
	}
	b.WriteString("\n### Renders\n\n")
	s.renders(ctx, b, post.ID)
	b.WriteString("\n### Open comments\n\n")
	s.openComments(ctx, b, post.ID)
	b.WriteString("\n---\n\n")
	return st
}

func (s *Service) takeText(ctx context.Context, bt contract.Beat) (text string, voiced, over bool) {
	if s.d.Services.Voice == nil {
		return na, false, false
	}
	if bt.TakeID == "" {
		return "no take yet", false, false
	}
	t, err := s.d.Services.Voice.Take(ctx, bt.TakeID)
	if err != nil {
		return "no take yet", false, false
	}
	text = secs(t.DurationMS) + " s"
	if t.OverrunMS > 0 {
		text += " · overrun " + secs(t.OverrunMS) + " s"
		over = true
	}
	return text, true, over
}

func (s *Service) renders(ctx context.Context, b *strings.Builder, postID string) {
	if s.d.Services.Rendering == nil {
		b.WriteString(na + "\n")
		return
	}
	list, err := s.d.Services.Rendering.Renders(ctx, postID)
	if err != nil || len(list) == 0 {
		b.WriteString("No renders yet.\n")
		return
	}
	for _, r := range list {
		name := "not written yet"
		if r.OutputAssetID != "" && s.d.Services.Media != nil {
			if a, err := s.d.Services.Media.Get(ctx, r.OutputAssetID); err == nil {
				name = a.Name
			}
		}
		fmt.Fprintf(b, "- %s · %s\n", name, r.Status)
	}
}

func (s *Service) openComments(ctx context.Context, b *strings.Builder, postID string) {
	list, err := s.Comments(ctx, postID)
	if err != nil {
		b.WriteString("The comments could not be read.\n")
		return
	}
	names := s.names(ctx)
	n := 0
	for _, c := range list {
		if c.Resolved {
			continue
		}
		n++
		who := names[c.AuthorID]
		if who == "" {
			who = "someone"
		}
		on := c.TargetKind
		if c.TargetID != "" {
			on += " " + c.TargetID
		}
		fmt.Fprintf(b, "- %s on %s:\n", who, on)
		for _, line := range strings.Split(strings.TrimSpace(c.Body), "\n") {
			fmt.Fprintf(b, "  > %s\n", line)
		}
	}
	if n == 0 {
		b.WriteString("No open comments.\n")
	}
}

func (s *Service) names(ctx context.Context) map[string]string {
	out := map[string]string{}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id, CASE WHEN display != '' THEN display ELSE name END FROM users`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, n string
		if rows.Scan(&id, &n) == nil {
			out[id] = n
		}
	}
	return out
}
