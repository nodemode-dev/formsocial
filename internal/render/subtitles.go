package render

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type cue struct {
	start, end int64
	text       string
}

func cues(beats []contract.Beat, durMS int64) []cue {
	var out []cue
	for _, b := range beats {
		text := strings.TrimSpace(b.Line)
		end := min(b.EndMS, durMS)
		if text == "" || b.StartMS < 0 || end <= b.StartMS {
			continue
		}
		out = append(out, cue{start: b.StartMS, end: end, text: text})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

func stamp(ms int64, sep string) string {
	h := ms / 3_600_000
	m := ms / 60_000 % 60
	s := ms / 1000 % 60
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", h, m, s, sep, ms%1000)
}

func vtt(list []cue) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i, c := range list {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c.start, "."), stamp(c.end, "."), strings.ReplaceAll(c.text, "-->", "->"))
	}
	return b.String()
}

func srt(list []cue) string {
	var b strings.Builder
	for i, c := range list {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c.start, ","), stamp(c.end, ","), c.text)
	}
	return b.String()
}

func (s *Service) writeSubtitles(ctx context.Context, scriptID, dir string, durMS int64) error {
	if scriptID == "" {
		return nil
	}
	sc, err := s.d.Services.Scripts.Get(ctx, scriptID)
	if err != nil {
		return err
	}
	list := cues(sc.Beats, durMS)
	if err := os.WriteFile(filepath.Join(dir, "subtitles.vtt"), []byte(vtt(list)), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "subtitles.srt"), []byte(srt(list)), 0o600)
}
