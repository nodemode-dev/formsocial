package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type probeOut struct {
	Streams []struct {
		CodecType   string `json:"codec_type"`
		CodecName   string `json:"codec_name"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		RFrameRate  string `json:"r_frame_rate"`
		AvgFrame    string `json:"avg_frame_rate"`
		Duration    string `json:"duration"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

var imageCodecs = map[string]bool{"png": true, "mjpeg": true, "jpeg2000": true, "webp": true, "gif": true, "bmp": true, "tiff": true, "apng": true}

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".bmp": true, ".tif": true, ".tiff": true}
var videoExts = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".webm": true, ".mkv": true, ".avi": true}
var audioExts = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true, ".flac": true}

func kindFromExt(ext string) string {
	ext = strings.ToLower(ext)
	switch {
	case imageExts[ext]:
		return "image"
	case videoExts[ext]:
		return "video"
	case audioExts[ext]:
		return "audio"
	}
	return ""
}

var mimeTypes = map[string]string{
	".mp4": "video/mp4", ".mov": "video/quicktime", ".m4v": "video/x-m4v", ".webm": "video/webm", ".mkv": "video/x-matroska", ".avi": "video/x-msvideo",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif", ".bmp": "image/bmp", ".tif": "image/tiff", ".tiff": "image/tiff",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac",
}

func mimeFor(ext, kind string) string {
	if m := mimeTypes[strings.ToLower(ext)]; m != "" {
		return m
	}
	switch kind {
	case "video":
		return "video/mp4"
	case "audio":
		return "audio/mpeg"
	case "image":
		return "image/jpeg"
	}
	return "application/octet-stream"
}

func parseRate(s string) float64 {
	a, b, ok := strings.Cut(s, "/")
	if !ok {
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	n, _ := strconv.ParseFloat(a, 64)
	d, _ := strconv.ParseFloat(b, 64)
	if d == 0 {
		return 0
	}
	return n / d
}

func aspectOf(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	ratio := float64(w) / float64(h)
	known := []struct {
		name string
		r    float64
	}{{"4x5", 4.0 / 5}, {"9x16", 9.0 / 16}, {"16x9", 16.0 / 9}, {"1x1", 1}}
	for _, k := range known {
		if math.Abs(ratio-k.r)/k.r <= 0.01 {
			return k.name
		}
	}
	return strconv.Itoa(w) + "x" + strconv.Itoa(h)
}

func (s *Service) probe(ctx context.Context, path string, a *contract.Asset) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.d.Config.FFprobe, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return "ffprobe is not installed, so only the file name and size are known. Install ffprobe to read the size and length.", nil
		}
		return "", err
	}
	var p probeOut
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		return "", err
	}
	hasVideo, stillImage := false, false
	for _, st := range p.Streams {
		switch st.CodecType {
		case "video":
			if st.Disposition.AttachedPic == 1 {
				continue
			}
			if !hasVideo {
				hasVideo = true
				a.Width, a.Height = st.Width, st.Height
				a.VCodec = st.CodecName
				fps := parseRate(st.AvgFrame)
				if fps <= 0 {
					fps = parseRate(st.RFrameRate)
				}
				a.FPS = math.Round(fps*100) / 100
				if imageCodecs[st.CodecName] && st.Duration == "" && p.Format.Duration == "" {
					stillImage = true
				}
				if d, err := strconv.ParseFloat(st.Duration, 64); err == nil && d > 0 {
					a.DurationMS = int64(math.Round(d * 1000))
				}
			}
		case "audio":
			if !a.HasAudio {
				a.HasAudio = true
				a.ACodec = st.CodecName
			}
		}
	}
	if d, err := strconv.ParseFloat(p.Format.Duration, 64); err == nil && d > 0 {
		a.DurationMS = int64(math.Round(d * 1000))
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case hasVideo && (stillImage || imageExts[ext] && !videoExts[ext]):
		a.Kind = "image"
		a.DurationMS, a.FPS = 0, 0
	case hasVideo:
		a.Kind = "video"
	case a.HasAudio:
		a.Kind = "audio"
	}
	a.Aspect = aspectOf(a.Width, a.Height)
	return "", nil
}

func (s *Service) makePoster(ctx context.Context, src, dst string, durMS int64) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	at := 1.0
	if durMS > 0 && durMS < 1000 {
		at = float64(durMS) / 2000
	}
	cmd := exec.CommandContext(ctx, s.d.Config.FFmpeg, "-v", "error", "-y", "-ss", strconv.FormatFloat(at, 'f', 3, 64), "-i", src, "-frames:v", "1", "-q:v", "3", dst)
	return cmd.Run()
}
