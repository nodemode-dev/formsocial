package agentlookup

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

func init() {
	Register("ollama", Program{Title: "Ollama", Probe: "/api/version", Note: "start it on the computer FormSocial runs on with: ollama serve"})
}

var reached struct {
	sync.Mutex
	at   map[string]time.Time
	seen map[string]Found
}

func Reach(ctx context.Context, program, base string, fresh bool) Found {
	spec := Programs[program]
	base = strings.TrimRight(base, "/")
	address := base + spec.Probe
	reached.Lock()
	if reached.at == nil {
		reached.at, reached.seen = map[string]time.Time{}, map[string]Found{}
	}
	if at, ok := reached.at[address]; ok && !fresh && time.Since(at) < 15*time.Second {
		f := reached.seen[address]
		reached.Unlock()
		return f
	}
	reached.Unlock()
	found := Found{Program: program, Title: spec.Title, State: "missing", Looked: []string{}}
	if spec.Probe == "" || base == "" {
		found.Looked = append(found.Looked, "no web address is set")
		return found
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err == nil {
		var res *http.Response
		res, err = http.DefaultClient.Do(req)
		if err == nil {
			raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
			res.Body.Close()
			var body struct {
				Version string `json:"version"`
			}
			switch {
			case res.StatusCode != http.StatusOK:
				found.Path, found.How, found.State = base, "http", "broken"
				found.Error = "it answered with status " + strconv.Itoa(res.StatusCode)
			case json.Unmarshal(raw, &body) != nil:
				found.Path, found.How, found.State = base, "http", "broken"
				found.Error = "its answer was not the version it should send"
			default:
				found.Path, found.How, found.State, found.Version = base, "http", "runs", body.Version
			}
		}
	}
	if err != nil {
		found.Looked = append(found.Looked, address+" (no answer)")
	}
	reached.Lock()
	reached.at[address], reached.seen[address] = time.Now(), found
	reached.Unlock()
	return found
}
