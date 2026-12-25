package post

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const xURLCost = 23

var bareLinkEndings = map[string]bool{
	"com": true, "net": true, "org": true, "io": true, "dev": true, "app": true, "ai": true, "co": true,
	"me": true, "sh": true, "gg": true, "tv": true, "xyz": true, "info": true, "biz": true, "uk": true,
	"de": true, "fr": true, "es": true, "it": true, "nl": true, "se": true, "no": true, "fi": true,
	"pl": true, "jp": true, "cn": true, "br": true, "in": true, "au": true, "ca": true, "us": true,
	"eu": true, "to": true, "ly": true, "so": true, "run": true, "new": true, "page": true, "site": true,
	"link": true, "blog": true, "social": true, "cloud": true, "edu": true, "gov": true,
}

func Measure(platformID, body, link string) (count, limit int) {
	p, ok := lookup(platformID)
	link = strings.TrimSpace(link)
	if link != "" && strings.Contains(body, link) {
		link = ""
	}
	if !ok {
		return utf8.RuneCountInString(joinLink(body, link)), 0
	}
	limit = p.spec.TextLimit
	if p.counter == countX {
		count = countXText(body)
		if link != "" {
			if body != "" {
				count++
			}
			count += xURLCost
		}
		return count, limit
	}
	text := joinLink(body, link)
	switch p.counter {
	case countUTF16:
		count = len(utf16.Encode([]rune(text)))
	case countBytes:
		count = len(text)
	case countThreads:
		for _, c := range clusters(text) {
			if isEmoji(c) {
				count += len(c)
			} else {
				count += utf8.RuneCountInString(c)
			}
		}
	case countGraphemes:
		count = len(clusters(text))
	default:
		count = utf8.RuneCountInString(text)
	}
	return count, limit
}

func joinLink(body, link string) string {
	switch {
	case link == "":
		return body
	case body == "":
		return link
	}
	return body + " " + link
}

func countXText(body string) int {
	n := 0
	last := 0
	for _, span := range findURLs(body) {
		n += xWeight(body[last:span[0]])
		n += xURLCost
		last = span[1]
	}
	return n + xWeight(body[last:])
}

func xWeight(s string) int {
	n := 0
	for _, c := range clusters(s) {
		if isEmoji(c) {
			n += 2
			continue
		}
		for _, r := range c {
			n += xRuneWeight(r)
		}
	}
	return n
}

func xRuneWeight(r rune) int {
	switch {
	case r <= 4351, r >= 8192 && r <= 8205, r >= 8208 && r <= 8223, r >= 8242 && r <= 8247:
		return 1
	}
	return 2
}

func clusters(s string) []string {
	var out []string
	start := 0
	prev := rune(-1)
	regional := 0
	for i, r := range s {
		if i == 0 {
			prev = r
			if isRegional(r) {
				regional = 1
			}
			continue
		}
		join := false
		switch {
		case prev == '\r' && r == '\n':
			join = true
		case prev == 0x200D:
			join = true
		case extends(r):
			join = true
		case isRegional(r) && isRegional(prev) && regional%2 == 1:
			join = true
		}
		if isRegional(r) {
			regional++
		} else {
			regional = 0
		}
		if !join {
			out = append(out, s[start:i])
			start = i
			if isRegional(r) {
				regional = 1
			}
		}
		prev = r
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func extends(r rune) bool {
	switch {
	case r == 0x200D, r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0100 && r <= 0xE01EF:
		return true
	case r >= 0x1F3FB && r <= 0x1F3FF, r >= 0xE0020 && r <= 0xE007F:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc)
}

func isRegional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func isEmoji(c string) bool {
	r, _ := utf8.DecodeRuneInString(c)
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF, r >= 0x2300 && r <= 0x23FF, r >= 0x2B00 && r <= 0x2BFF:
		return true
	}
	return strings.ContainsRune(c, 0xFE0F) || strings.ContainsRune(c, 0x20E3)
}

func findURLs(s string) [][2]int {
	var spans [][2]int
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		j := i
		for j < len(s) {
			r2, sz := utf8.DecodeRuneInString(s[j:])
			if unicode.IsSpace(r2) {
				break
			}
			j += sz
		}
		a, b := trimToken(s, i, j)
		if a < b && looksLikeURL(s[a:b]) {
			spans = append(spans, [2]int{a, b})
		}
		i = j
	}
	return spans
}

func trimToken(s string, a, b int) (int, int) {
	for a < b && strings.ContainsRune("(<[\"'", rune(s[a])) {
		a++
	}
	for b > a && strings.ContainsRune(".,;:!?)>]\"'", rune(s[b-1])) {
		b--
	}
	return a, b
}

func looksLikeURL(tok string) bool {
	lower := strings.ToLower(tok)
	for _, scheme := range []string{"https://", "http://"} {
		if strings.HasPrefix(lower, scheme) {
			return len(tok) > len(scheme)
		}
	}
	if strings.HasPrefix(tok, "@") || strings.HasPrefix(tok, "#") {
		return false
	}
	host := tok
	if k := strings.IndexAny(host, "/?#"); k >= 0 {
		host = host[:k]
	}
	if strings.Contains(host, "@") || strings.Contains(host, ":") {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return false
		}
		for _, c := range l {
			if !(c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				return false
			}
		}
	}
	return bareLinkEndings[strings.ToLower(labels[len(labels)-1])]
}
