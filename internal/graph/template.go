package graph

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	maxFlatKeys  = 300
	maxFlatDepth = 4
	maxFlatValue = 20000
)

type scope struct {
	post       *contract.Post
	trigger    map[string]string
	steps      map[string]map[string]any
	runID      string
	recipeID   string
	recipeName string
}

func (sc *scope) lookup(name string) string {
	head, rest, _ := strings.Cut(name, ".")
	switch head {
	case "post":
		if sc.post == nil {
			return ""
		}
		p := sc.post
		switch rest {
		case "id":
			return p.ID
		case "title":
			return p.Title
		case "caption":
			return p.Caption
		case "app_id":
			return p.AppID
		case "series":
			return p.Series
		case "status":
			return p.Status
		case "publish_at":
			return strconv.FormatInt(p.PublishAt, 10)
		}
	case "trigger":
		return sc.trigger[rest]
	case "steps":
		id, key, _ := strings.Cut(rest, ".")
		if out, ok := sc.steps[id]; ok {
			return text(out[key])
		}
	case "run":
		if rest == "id" {
			return sc.runID
		}
	case "recipe":
		switch rest {
		case "id":
			return sc.recipeID
		case "name":
			return sc.recipeName
		}
	}
	return ""
}

func fill(in string, sc *scope) string {
	if !strings.Contains(in, "{{") {
		return in
	}
	var b strings.Builder
	for {
		i := strings.Index(in, "{{")
		if i < 0 {
			b.WriteString(in)
			break
		}
		j := strings.Index(in[i+2:], "}}")
		if j < 0 {
			b.WriteString(in)
			break
		}
		b.WriteString(in[:i])
		b.WriteString(sc.lookup(strings.TrimSpace(in[i+2 : i+2+j])))
		in = in[i+2+j+2:]
	}
	return b.String()
}

func placeholders(in string) []string {
	var out []string
	for {
		i := strings.Index(in, "{{")
		if i < 0 {
			return out
		}
		j := strings.Index(in[i+2:], "}}")
		if j < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(in[i+2:i+2+j]))
		in = in[i+2+j+2:]
	}
}

func text(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		return t.String()
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "0", "no", "false", "off":
		return false
	}
	return true
}

func flatten(raw []byte) map[string]string {
	out := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return out
	}
	walk(out, "", v, 0)
	return out
}

func walk(out map[string]string, prefix string, v any, depth int) {
	if len(out) >= maxFlatKeys {
		return
	}
	join := func(k string) string {
		if prefix == "" {
			return k
		}
		return prefix + "." + k
	}
	switch t := v.(type) {
	case map[string]any:
		if depth >= maxFlatDepth {
			return
		}
		for k, val := range t {
			walk(out, join(k), val, depth+1)
		}
	case []any:
		if depth >= maxFlatDepth {
			return
		}
		for i, val := range t {
			walk(out, join(strconv.Itoa(i)), val, depth+1)
		}
	default:
		if prefix == "" {
			return
		}
		s := text(t)
		if len(s) > maxFlatValue {
			s = cut(s, maxFlatValue)
		}
		out[prefix] = s
	}
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n]
}
