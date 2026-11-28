package graph

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

func span(from, to int64) string {
	if from == 0 || to == 0 || to < from {
		return ""
	}
	d := time.Duration(to-from) * time.Millisecond
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

func clip(v string, n int) string {
	v = strings.ReplaceAll(v, "\n", " ")
	if len(v) <= n {
		return v
	}
	return cut(v, n) + "..."
}

func pairs(raw string, skip ...string) string {
	m := outputMap(raw)
	keys := make([]string, 0, len(m))
	for k := range m {
		if !contains(skip, k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+clip(text(m[k]), 80))
	}
	return strings.Join(parts, "  ")
}

func (s *Service) Log(ctx context.Context, runID string) (string, error) {
	st, err := s.load(ctx, runID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Run %s of %q\n", st.run.ID, st.rc.RecipeName)
	fmt.Fprintf(&b, "Trigger: %s", st.trig.Kind)
	if st.run.PostID != "" {
		title := ""
		if p := s.post(ctx, st.run.PostID); p != nil {
			title = fmt.Sprintf(" (%q)", p.Title)
		}
		fmt.Fprintf(&b, " for post %s%s", st.run.PostID, title)
	}
	b.WriteString("\n")
	if len(st.trig.Payload) > 0 {
		fmt.Fprintf(&b, "Trigger data: %s\n", pairs(jsonText(st.trig.Payload)))
	}
	fmt.Fprintf(&b, "Status: %s", st.run.Status)
	if d := span(st.run.StartedAt, st.run.FinishedAt); d != "" {
		fmt.Fprintf(&b, " after %s", d)
	}
	b.WriteString("\n")
	if st.rc.Note != "" {
		fmt.Fprintf(&b, "Note: %s\n", st.rc.Note)
	}
	for i, row := range st.rows {
		step, _ := st.step(row.StepID)
		name := step.Name
		if name == "" {
			name = row.Kind
		}
		fmt.Fprintf(&b, "\n%2d. %-10s %-14s %-8s", i+1, row.StepID, row.Kind, row.Status)
		if row.Attempts > 1 {
			fmt.Fprintf(&b, " %d tries", row.Attempts)
		}
		if d := span(row.StartedAt, row.FinishedAt); d != "" {
			fmt.Fprintf(&b, " %s", d)
		}
		fmt.Fprintf(&b, "  %s\n", name)
		if len(step.Needs) > 0 {
			fmt.Fprintf(&b, "      needs:  %s\n", strings.Join(step.Needs, ", "))
		}
		if in := pairs(row.Input); in != "" {
			fmt.Fprintf(&b, "      input:  %s\n", in)
		}
		if out := pairs(row.Output, "results", "markdown"); out != "" {
			fmt.Fprintf(&b, "      output: %s\n", out)
		}
		for _, o := range outcomesOf(row.Output) {
			line := fmt.Sprintf("      - %s: %s", o.Platform, o.State)
			for _, extra := range []string{o.Note, o.Error, o.RemoteURL, o.OpenURL} {
				if extra != "" {
					line += ", " + clip(extra, 100)
				}
			}
			b.WriteString(line + "\n")
		}
		if row.Error != "" {
			fmt.Fprintf(&b, "      error:  %s\n", row.Error)
		}
	}
	return b.String(), nil
}

func outcomesOf(raw string) []outcome {
	var v struct {
		Results []outcome `json:"results"`
	}
	_ = jsonUnmarshal(raw, &v)
	return v.Results
}
