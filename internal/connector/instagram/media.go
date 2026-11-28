package instagram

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
	captionLimit = 2200
	hashtagLimit = 30
	mentionLimit = 20
	imageMax     = 8 << 20
	videoMax     = 300 * 1000 * 1000
	videoBitrate = 25_000_000 + 128_000
	pollRounds   = 5
)

var (
	hashtagRe = regexp.MustCompile(`(^|\s)#[^\s#]+`)
	mentionRe = regexp.MustCompile(`(^|\s)@[A-Za-z0-9._]+`)
	digitsRe  = regexp.MustCompile(`\d{6,8}`)
)

func buildCaption(req contract.PublishRequest) (string, []string) {
	body := strings.TrimSpace(req.Variant.Body)
	if body == "" {
		body = strings.TrimSpace(req.Post.Caption)
	}
	link := strings.TrimSpace(req.Variant.Link)
	if link == "" {
		return body, nil
	}
	note := "Instagram does not make links in captions clickable, so the link is there for people to copy."
	if body == "" {
		return link, []string{note}
	}
	return body + "\n" + link, []string{note}
}

func validate(a *contract.Asset, caption string) []string {
	var p []string
	if n := utf8.RuneCountInString(caption); n > captionLimit {
		p = append(p, fmt.Sprintf("Instagram refuses captions over %d characters and this one has %d. Shorten it and publish again.", captionLimit, n))
	}
	if n := len(hashtagRe.FindAllString(caption, -1)); n > hashtagLimit {
		p = append(p, fmt.Sprintf("Instagram allows %d hashtags and the caption has %d. Remove some and publish again.", hashtagLimit, n))
	}
	if n := len(mentionRe.FindAllString(caption, -1)); n > mentionLimit {
		p = append(p, fmt.Sprintf("Instagram allows %d @ tags and the caption has %d. Remove some and publish again.", mentionLimit, n))
	}
	if a == nil {
		return append(p, "Instagram needs an image or a video for every post. Add one to the post and publish again.")
	}
	switch a.Kind {
	case "image":
		p = append(p, imageProblems(a)...)
	case "video":
		p = append(p, videoProblems(a)...)
	default:
		p = append(p, "Instagram takes an image or a video, and this file is neither. Pick an image or a video and publish again.")
	}
	return p
}

func imageProblems(a *contract.Asset) []string {
	var p []string
	if f := format(a); f != "jpeg" {
		p = append(p, fmt.Sprintf("Instagram takes JPEG images only, and this image is %s. Save it as a JPEG and publish again.", strings.ToUpper(f)))
	}
	if a.Bytes > imageMax {
		p = append(p, fmt.Sprintf("Instagram takes images up to 8 MB, and this one is %s. Make it smaller and publish again.", megabytes(a.Bytes)))
	}
	if a.Width > 0 && a.Height > 0 {
		r := float64(a.Width) / float64(a.Height)
		if r < 0.8-0.005 || r > 1.91+0.005 {
			p = append(p, fmt.Sprintf("Instagram takes images from 4:5 (tall) to 1.91:1 (wide), and this one is %dx%d. Use the 4:5 size and publish again.", a.Width, a.Height))
		}
	}
	return p
}

func videoProblems(a *contract.Asset) []string {
	var p []string
	if f := format(a); f != "mp4" && f != "mov" {
		p = append(p, fmt.Sprintf("Instagram takes MP4 or MOV videos, and this one is %s. Export it as MP4 and publish again.", strings.ToUpper(f)))
	}
	if a.Bytes > videoMax {
		p = append(p, fmt.Sprintf("Instagram takes videos up to 300 MB, and this one is %s. Make it smaller and publish again.", megabytes(a.Bytes)))
	}
	if a.DurationMS > 0 && a.DurationMS < 3000 {
		p = append(p, "Instagram takes Reels of at least 3 seconds. Use a longer video and publish again.")
	}
	if a.DurationMS > 15*60*1000 {
		p = append(p, "Instagram takes Reels of at most 15 minutes. Use a shorter video and publish again.")
	}
	if a.FPS > 0 && (a.FPS < 23 || a.FPS > 60) {
		p = append(p, fmt.Sprintf("Instagram takes Reels at 23 to 60 frames a second, and this one is %s. Export it again at 30 and publish again.", strconv.FormatFloat(a.FPS, 'f', -1, 64)))
	}
	if a.Width > 1920 {
		p = append(p, fmt.Sprintf("Instagram takes Reels up to 1920 pixels wide, and this one is %d. Export it smaller and publish again.", a.Width))
	}
	if a.Width > 0 && a.Height > 0 {
		r := float64(a.Width) / float64(a.Height)
		if r < 0.01 || r > 10 {
			p = append(p, fmt.Sprintf("Instagram cannot use a video shaped %dx%d. Use the 9:16 size and publish again.", a.Width, a.Height))
		}
	}
	if v := strings.ToLower(a.VCodec); v != "" && v != "h264" && v != "hevc" {
		p = append(p, fmt.Sprintf("Instagram takes H.264 or HEVC video, and this one is %s. Export it as H.264 and publish again.", a.VCodec))
	}
	if c := strings.ToLower(a.ACodec); a.HasAudio && c != "" && c != "aac" {
		p = append(p, fmt.Sprintf("Instagram takes AAC sound, and this video has %s. Export it with AAC sound and publish again.", a.ACodec))
	}
	if a.DurationMS > 0 && a.Bytes > 0 && a.Bytes*8*1000/a.DurationMS > videoBitrate {
		p = append(p, "Instagram takes Reels up to 25 Mbps, and this video is larger than that for its length. Export it at a lower bitrate and publish again.")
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

var subcodes = map[int]string{
	2207001: "there was a server error at Instagram. Publish again in a few minutes.",
	2207003: "fetching the file took too long. Publish again.",
	2207004: "the image is larger than 8 MB. Make it smaller and publish again.",
	2207005: "the image format is not supported. Save it as a JPEG and publish again.",
	2207006: "the media could not be found, often because the token ran out. Check the account and publish again.",
	2207008: "the prepared post is not available right now. Publish again in a minute.",
	2207009: "the image shape is outside 4:5 to 1.91:1. Use the 4:5 size and publish again.",
	2207010: "the caption is too long. Shorten it to 2200 characters and publish again.",
	2207020: "the prepared post ran out. Publish again to start over.",
	2207026: "the video format is not supported. Export it as MP4 and publish again.",
	2207027: "the post was not ready yet. Publish again in a few minutes.",
	2207032: "the post could not be created. Publish again.",
	2207042: "the daily publishing limit is used up. Publish again tomorrow.",
	2207050: "the Instagram account is restricted or inactive. Check it in the Instagram app.",
	2207051: "the post was flagged as spam. Change the post before trying again.",
	2207052: "the file could not be fetched from FormSocial. Check that FORMSOCIAL_PUBLIC_URL is a public https address and publish again.",
	2207053: "an unknown upload error happened. Publish again.",
}

func reason(status string) string {
	if m := digitsRe.FindString(status); m != "" {
		if n, err := strconv.Atoi(m); err == nil {
			if why, ok := subcodes[n]; ok {
				return why
			}
		}
	}
	s := strings.TrimSpace(status)
	if s == "" {
		return "no reason was given. Check the file against Instagram's rules and publish again."
	}
	return "the reason given was \"" + s + "\". Check the file against Instagram's rules and publish again."
}
