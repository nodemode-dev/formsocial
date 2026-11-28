package threads

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	textLimit = 500
	linkLimit = 5
	imageMax  = 8 << 20
	videoMax  = 1 << 30
	videoRate = 100_000_000 + 128_000
)

var linkRe = regexp.MustCompile(`https?://[^\s]+`)

type threadPost struct {
	mediaType      string
	text           string
	linkAttachment string
	mediaURL       string
}

func buildPost(req contract.PublishRequest) threadPost {
	body := strings.TrimSpace(req.Variant.Body)
	if body == "" {
		body = strings.TrimSpace(req.Post.Caption)
	}
	link := strings.TrimSpace(req.Variant.Link)
	p := threadPost{mediaType: "TEXT", text: body}
	if req.Asset != nil {
		switch req.Asset.Kind {
		case "image":
			p.mediaType = "IMAGE"
		case "video":
			p.mediaType = "VIDEO"
		default:
			p.mediaType = req.Asset.Kind
		}
	}
	if link == "" {
		return p
	}
	if p.mediaType == "TEXT" {
		p.linkAttachment = link
		if body == "" {
			p.text = link
		}
		return p
	}
	if body == "" {
		p.text = link
	} else {
		p.text = body + "\n" + link
	}
	return p
}

func textLength(s string) int {
	n := 0
	for _, r := range s {
		if isEmoji(r) {
			n += utf8.RuneLen(r)
		} else {
			n++
		}
	}
	return n
}

func isEmoji(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x2300 && r <= 0x23FF, r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r == 0xFE0F || r == 0x200D || (r >= 0xE0020 && r <= 0xE007F):
		return true
	}
	return false
}

func linkCount(p threadPost) int {
	seen := map[string]bool{}
	for _, l := range linkRe.FindAllString(p.text, -1) {
		seen[strings.TrimRight(l, ".,;:!?)")] = true
	}
	if p.linkAttachment != "" {
		seen[p.linkAttachment] = true
	}
	return len(seen)
}

func validate(a *contract.Asset, p threadPost) []string {
	var out []string
	if strings.TrimSpace(p.text) == "" && a == nil {
		out = append(out, "Threads needs some text for a post with no image or video. Write the post and publish again.")
	}
	if n := textLength(p.text); n > textLimit {
		out = append(out, fmt.Sprintf("Threads refuses posts over %d characters and this one counts %d (each emoji counts as several). Shorten it to %d and publish again.", textLimit, n, textLimit))
	}
	if n := linkCount(p); n > linkLimit {
		out = append(out, fmt.Sprintf("Threads allows %d links in a post and this one has %d. Remove some and publish again.", linkLimit, n))
	}
	if a == nil {
		return out
	}
	switch a.Kind {
	case "image":
		out = append(out, imageProblems(a)...)
	case "video":
		out = append(out, videoProblems(a)...)
	default:
		out = append(out, "Threads takes an image or a video, and this file is neither. Pick an image or a video, or post text only.")
	}
	return out
}

func imageProblems(a *contract.Asset) []string {
	var p []string
	if f := format(a); f != "jpeg" && f != "png" {
		p = append(p, fmt.Sprintf("Threads takes JPEG or PNG images, and this one is %s. Save it as a JPEG and publish again.", strings.ToUpper(f)))
	}
	if a.Bytes > imageMax {
		p = append(p, fmt.Sprintf("Threads takes images up to 8 MB, and this one is %s. Make it smaller and publish again.", megabytes(a.Bytes)))
	}
	if a.Width > 0 && a.Height > 0 && float64(a.Width)/float64(a.Height) > 10 {
		p = append(p, fmt.Sprintf("Threads cannot use an image shaped %dx%d. Use the 4:5 size and publish again.", a.Width, a.Height))
	}
	return p
}

func videoProblems(a *contract.Asset) []string {
	var p []string
	if f := format(a); f != "mp4" && f != "mov" {
		p = append(p, fmt.Sprintf("Threads takes MP4 or MOV videos, and this one is %s. Export it as MP4 and publish again.", strings.ToUpper(f)))
	}
	if a.Bytes > videoMax {
		p = append(p, fmt.Sprintf("Threads takes videos up to 1 GB, and this one is %s. Make it smaller and publish again.", megabytes(a.Bytes)))
	}
	if a.DurationMS > 300*1000 {
		p = append(p, "Threads takes videos of at most 5 minutes. Use a shorter video and publish again.")
	}
	if a.FPS > 0 && (a.FPS < 23 || a.FPS > 60) {
		p = append(p, fmt.Sprintf("Threads takes videos at 23 to 60 frames a second, and this one is %s. Export it again at 30 and publish again.", strconv.FormatFloat(a.FPS, 'f', -1, 64)))
	}
	if a.Width > 1920 {
		p = append(p, fmt.Sprintf("Threads takes videos up to 1920 pixels wide, and this one is %d. Export it smaller and publish again.", a.Width))
	}
	if a.Width > 0 && a.Height > 0 {
		r := float64(a.Width) / float64(a.Height)
		if r < 0.01 || r > 10 {
			p = append(p, fmt.Sprintf("Threads cannot use a video shaped %dx%d. Use the 9:16 or 4:5 size and publish again.", a.Width, a.Height))
		}
	}
	if v := strings.ToLower(a.VCodec); v != "" && v != "h264" && v != "hevc" {
		p = append(p, fmt.Sprintf("Threads takes H.264 or HEVC video, and this one is %s. Export it as H.264 and publish again.", a.VCodec))
	}
	if c := strings.ToLower(a.ACodec); a.HasAudio && c != "" && c != "aac" {
		p = append(p, fmt.Sprintf("Threads takes AAC sound, and this video has %s. Export it with AAC sound and publish again.", a.ACodec))
	}
	if a.DurationMS > 0 && a.Bytes > 0 && a.Bytes*8*1000/a.DurationMS > videoRate {
		p = append(p, "Threads takes videos up to 100 Mbps, and this video is larger than that for its length. Export it at a lower bitrate and publish again.")
	}
	return p
}

func format(a *contract.Asset) string {
	m := strings.ToLower(a.Mime)
	switch {
	case m == "image/jpeg" || m == "image/jpg":
		return "jpeg"
	case m == "image/png":
		return "png"
	case m == "video/mp4":
		return "mp4"
	case m == "video/quicktime":
		return "mov"
	case strings.Contains(m, "/") && !strings.HasSuffix(m, "/octet-stream"):
		return m[strings.Index(m, "/")+1:]
	}
	switch ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(a.Name), ".")); ext {
	case "jpg", "jpeg":
		return "jpeg"
	case "":
		return "an unknown type"
	default:
		return ext
	}
}

func megabytes(n int64) string {
	return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
}

var reasons = map[string]string{
	"FAILED_DOWNLOADING_VIDEO":     "the video could not be fetched from FormSocial. Check that FORMSOCIAL_PUBLIC_URL is a public https address and publish again.",
	"FAILED_PROCESSING_AUDIO":      "the sound could not be processed. Export the video with AAC sound and publish again.",
	"FAILED_PROCESSING_VIDEO":      "the video could not be processed. Export it as H.264 MP4 and publish again.",
	"INVALID_ASPEC_RATIO":          "the shape of the video is not accepted. Use the 9:16 or 4:5 size and publish again.",
	"INVALID_ASPECT_RATIO":         "the shape of the video is not accepted. Use the 9:16 or 4:5 size and publish again.",
	"INVALID_BIT_RATE":             "the video bitrate is not accepted. Export it at a lower bitrate and publish again.",
	"INVALID_DURATION":             "the video length is not accepted. Use a video of 5 minutes or less and publish again.",
	"INVALID_FRAME_RATE":           "the frame rate is not accepted. Export it at 30 frames a second and publish again.",
	"INVALID_AUDIO_CHANNELS":       "the sound channels are not accepted. Export it again with plain AAC sound and publish again.",
	"INVALID_AUDIO_CHANNEL_LAYOUT": "the sound channel layout is not accepted. Export it again with plain AAC sound and publish again.",
}

func reason(msg string) string {
	s := strings.TrimSpace(msg)
	if why, ok := reasons[strings.ToUpper(s)]; ok {
		return why
	}
	if s == "" || strings.EqualFold(s, "UNKNOWN") {
		return "no reason was given. Check the file against Threads' rules and publish again."
	}
	return "the reason given was \"" + s + "\". Check the file against Threads' rules and publish again."
}
