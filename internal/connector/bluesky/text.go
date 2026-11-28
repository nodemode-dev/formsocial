package bluesky

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	graphemeLimit = 300
	byteLimit     = 3000
)

var (
	urlRe = regexp.MustCompile(`https?://[^\s]+`)
	tagRe = regexp.MustCompile(`(^|[\s(])#([\p{L}\p{N}_]+)`)
)

type facet struct {
	Index    byteSlice      `json:"index"`
	Features []facetFeature `json:"features"`
}

type byteSlice struct {
	Start int `json:"byteStart"`
	End   int `json:"byteEnd"`
}

type facetFeature struct {
	Type string `json:"$type"`
	URI  string `json:"uri,omitempty"`
	Tag  string `json:"tag,omitempty"`
}

func compose(body, link string) string {
	text := strings.TrimSpace(body)
	link = strings.TrimSpace(link)
	if link != "" && !strings.Contains(text, link) {
		if text != "" {
			text += "\n"
		}
		text += link
	}
	return text
}

func graphemes(s string) int {
	n := 0
	joined := false
	riOdd := false
	prevCR := false
	for _, r := range s {
		switch {
		case r == '\n' && prevCR:
			prevCR = false
			continue
		case r == 0x200D:
			joined = true
			continue
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc),
			r >= 0xFE00 && r <= 0xFE0F,
			r >= 0x1F3FB && r <= 0x1F3FF,
			r >= 0xE0020 && r <= 0xE007F:
			continue
		}
		prevCR = r == '\r'
		if joined {
			joined = false
			continue
		}
		if r >= 0x1F1E6 && r <= 0x1F1FF {
			riOdd = !riOdd
			if !riOdd {
				continue
			}
		} else {
			riOdd = false
		}
		n++
	}
	return n
}

func buildFacets(text string) []facet {
	var out []facet
	var urls [][2]int
	for _, m := range urlRe.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		for end > start && strings.ContainsRune(".,;:!?)]}'\"", rune(text[end-1])) {
			end--
		}
		urls = append(urls, [2]int{start, end})
		out = append(out, facet{
			Index:    byteSlice{start, end},
			Features: []facetFeature{{Type: "app.bsky.richtext.facet#link", URI: text[start:end]}},
		})
	}
	for _, m := range tagRe.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[4]-1, m[5]
		inURL := false
		for _, u := range urls {
			if start >= u[0] && start < u[1] {
				inURL = true
			}
		}
		if inURL {
			continue
		}
		out = append(out, facet{
			Index:    byteSlice{start, end},
			Features: []facetFeature{{Type: "app.bsky.richtext.facet#tag", Tag: text[m[4]:m[5]]}},
		})
	}
	return out
}
