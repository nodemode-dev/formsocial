package importer

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type voRow struct {
	startMS, endMS int64
	onScreen, line string
}

type voSection struct {
	seq      int
	number   string
	title    string
	files    []string
	lengthMS int64
	fullRead string
	rows     []voRow
}

var (
	headingRe  = regexp.MustCompile(`^###\s+(\d+)\s+\x{00B7}\s+(.+?)\s*$`)
	filesRe    = regexp.MustCompile(`\*\*Files:\*\*\s*(.*?)\s*(?:\x{00B7}|$)`)
	lengthRe   = regexp.MustCompile(`\*\*Length:\*\*\s*([0-9.]+)\s*s`)
	fullReadRe = regexp.MustCompile(`^\*\*Full read:\*\*\s*(.*)$`)
	timeRe     = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*[\x{2013}\x{2012}-]\s*([0-9]+(?:\.[0-9]+)?)\s*$`)
)

func toMS(text string) int64 {
	f, _ := strconv.ParseFloat(text, 64)
	return int64(math.Round(f * 1000))
}

func splitCells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	cells := []string{}
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if line[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(line[i])
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

func parseVO(text string, r *run) []voSection {
	var out []voSection
	var cur *voSection
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		if m := headingRe.FindStringSubmatch(line); m != nil {
			flush()
			cur = &voSection{seq: len(out) + 1, number: m[1], title: m[2]}
			continue
		}
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ") {
			flush()
			continue
		}
		if cur == nil {
			continue
		}
		if m := filesRe.FindStringSubmatch(line); m != nil && strings.Contains(line, "**Files:**") {
			for _, name := range strings.Split(m[1], ",") {
				if name = strings.TrimSpace(name); name != "" {
					cur.files = append(cur.files, name)
				}
			}
		}
		if m := lengthRe.FindStringSubmatch(line); m != nil {
			cur.lengthMS = toMS(m[1])
		}
		if m := fullReadRe.FindStringSubmatch(line); m != nil {
			cur.fullRead = strings.TrimSpace(m[1])
			continue
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitCells(line)
		if len(cells) < 3 {
			r.warn("Script %d (%s): a table row has fewer than three columns and was skipped.", cur.seq, cur.title)
			continue
		}
		t := timeRe.FindStringSubmatch(cells[0])
		if t == nil {
			continue
		}
		spoken := cells[len(cells)-1]
		switch {
		case strings.EqualFold(spoken, "(no VO)"):
			spoken = ""
		case strings.HasPrefix(spoken, "(") && strings.HasSuffix(spoken, ")"):
			r.warn("Script %d (%s): the VO cell %q is a note, so the line was left empty.", cur.seq, cur.title, spoken)
			spoken = ""
		}
		cur.rows = append(cur.rows, voRow{
			startMS:  toMS(t[1]),
			endMS:    toMS(t[2]),
			onScreen: strings.Join(cells[1:len(cells)-1], " | "),
			line:     spoken,
		})
	}
	flush()
	return out
}

func (s *Service) assetPosts(ctx context.Context) (map[string][]string, error) {
	list, err := s.allPosts(ctx)
	if err != nil {
		return nil, err
	}
	byName := map[string][]string{}
	for _, p := range list {
		full, err := s.posts().Get(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		for _, a := range full.Assets {
			byName[a.Name] = append(byName[a.Name], p.ID)
		}
	}
	return byName, nil
}

func (s *Service) VOScripts(ctx context.Context, markdownPath string) (contract.ImportReport, error) {
	r := newRun()
	text, err := readText(markdownPath)
	if err != nil {
		return r.ImportReport, err
	}
	sections := parseVO(text, r)
	if len(sections) == 0 {
		r.warn("No script sections were found. Each one must start with a line like: ### 01 · Title.")
		return r.ImportReport, nil
	}
	owners, err := s.assetPosts(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	existing, err := s.scripts().List(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	bySeq := map[int]contract.Script{}
	for _, sc := range existing {
		bySeq[sc.Seq] = sc
	}
	revs, err := s.loadRevs(ctx)
	if err != nil {
		return r.ImportReport, err
	}
	defer func() {
		if err := s.saveRevs(ctx, revs); err != nil {
			r.warn("The import could not remember which scripts it wrote, so the next import may overwrite edits made here.")
		}
	}()
	for _, sec := range sections {
		postID := ""
		for _, f := range sec.files {
			ids := owners[f]
			if len(ids) == 0 {
				continue
			}
			if postID == "" {
				postID = ids[0]
			} else if postID != ids[0] {
				r.warn("Script %d (%s): the files %s belong to more than one post. It was linked to the first.", sec.seq, sec.title, strings.Join(sec.files, ", "))
			}
		}
		in := contract.Script{
			PostID: postID, Seq: sec.seq, Number: sec.number, Title: sec.title,
			LengthMS: sec.lengthMS, FullRead: sec.fullRead, Status: "proposed", Beats: []contract.Beat{},
		}
		if prev, ok := bySeq[sec.seq]; ok && revs.changed(prev.ID, prev.Rev) {
			r.skip("Script %d (%s) was changed in FormSocial after it was imported, so the file did not overwrite it. To take the file's version, delete the script here and import again.", sec.seq, sec.title)
			continue
		}
		if prev, ok := bySeq[sec.seq]; ok {
			in.ID, in.Rev, in.Status, in.VoiceID, in.ModelID = prev.ID, prev.Rev, prev.Status, prev.VoiceID, prev.ModelID
			if postID == "" {
				in.PostID = prev.PostID
			}
		}
		if in.PostID == "" {
			r.warn("Script %d (%s) is not linked to a post: none of its files (%s) is attached to a post yet.", sec.seq, sec.title, strings.Join(sec.files, ", "))
		}
		if len(sec.rows) == 0 {
			r.warn("Script %d (%s) has no table rows, so it has no beats.", sec.seq, sec.title)
		}
		for i, row := range sec.rows {
			b := contract.Beat{Position: i, StartMS: row.startMS, EndMS: row.endMS, OnScreen: row.onScreen, Line: row.line}
			if prev, ok := bySeq[sec.seq]; ok && i < len(prev.Beats) {
				b.ID = prev.Beats[i].ID
			}
			in.Beats = append(in.Beats, b)
		}
		saved, err := s.scripts().Save(ctx, in)
		if err != nil {
			r.skip("Script %d (%s) was not saved: %s", sec.seq, sec.title, err.Error())
			continue
		}
		revs.revs[saved.ID] = saved.Rev
		r.Scripts++
		r.Beats += len(saved.Beats)
	}
	return r.ImportReport, nil
}
