package render

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

type stream struct {
	Index     int    `json:"index"`
	Type      string `json:"codec_type"`
	Codec     string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Packets   string `json:"nb_read_packets"`
	FrameRate string `json:"r_frame_rate"`
	Duration  string `json:"duration"`
}

type facts struct {
	Streams []stream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (f facts) of(kind string) []stream {
	var out []stream
	for _, st := range f.Streams {
		if st.Type == kind {
			out = append(out, st)
		}
	}
	return out
}

func seconds(v string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(n) {
		return 0
	}
	return n
}

func (st stream) fps() float64 {
	num, den, ok := strings.Cut(st.FrameRate, "/")
	if !ok {
		return seconds(st.FrameRate)
	}
	d := seconds(den)
	if d == 0 {
		return 0
	}
	return seconds(num) / d
}

func (st stream) packets() int {
	n, _ := strconv.Atoi(st.Packets)
	return n
}

func probe(ctx context.Context, ffprobe, path string) (facts, error) {
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-count_packets",
		"-show_entries", "stream=index,codec_type,codec_name,width,height,nb_read_packets,r_frame_rate,duration:format=duration",
		"-of", "json", path)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return facts{}, ctx.Err()
		}
		return facts{}, fmt.Errorf("ffprobe could not read %s: %s", path, tail(errb.String()))
	}
	var f facts
	if err := json.Unmarshal(out.Bytes(), &f); err != nil {
		return facts{}, fmt.Errorf("ffprobe gave an answer that could not be read: %w", err)
	}
	return f, nil
}

type loudness struct {
	Integrated float64 `json:"integrated_lufs"`
	TruePeak   float64 `json:"true_peak_db"`
}

var errNoLoudness = errors.New("no loudness summary")

func parseLoudness(stderr string) (loudness, error) {
	at := strings.LastIndex(stderr, "Summary:")
	if at < 0 {
		return loudness{}, errNoLoudness
	}
	summary := stderr[at:]
	read := func(label string) (float64, error) {
		i := strings.Index(summary, label)
		if i < 0 {
			return 0, errNoLoudness
		}
		fields := strings.Fields(summary[i+len(label):])
		if len(fields) == 0 {
			return 0, errNoLoudness
		}
		return strconv.ParseFloat(fields[0], 64)
	}
	in, err := read("I:")
	if err != nil {
		return loudness{}, err
	}
	tp, err := read("Peak:")
	if err != nil {
		return loudness{}, err
	}
	return loudness{Integrated: in, TruePeak: tp}, nil
}

func runFFmpeg(ctx context.Context, ffmpeg string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return errb.String(), ctx.Err()
	}
	if err != nil {
		return errb.String(), fmt.Errorf("ffmpeg could not finish the render. What it said last: %s", tail(errb.String()))
	}
	return errb.String(), nil
}

func tail(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

func commandLine(bin string, args []string) string {
	parts := []string{quote(bin)}
	for _, a := range args {
		parts = append(parts, quote(a))
	}
	return strings.Join(parts, " ")
}

func quote(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n'\"\\$;[]&|<>()*?!#`") {
		return a
	}
	return "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
}
