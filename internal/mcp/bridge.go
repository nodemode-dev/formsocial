package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	bridgeMax     = 4 << 20
	bridgeAnswer  = 64 << 20
	bridgeTimeout = waitMax + 30*time.Second
	bridgeSlots   = 4
	bridgeConnect = 5 * time.Second
	tokenHelp     = "make one in Settings, Agents, and set FORMSOCIAL_MCP_TOKEN to it"
)

type bridgeOut struct {
	mu sync.Mutex
	w  *bufio.Writer
}

func (o *bridgeOut) line(b []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, _ = o.w.Write(b)
	_ = o.w.WriteByte('\n')
	_ = o.w.Flush()
}

func (o *bridgeOut) fail(id json.RawMessage, code int, msg string) {
	if len(id) == 0 || string(id) == "null" {
		return
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	o.line(b)
}

func headerValue(v string) string {
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(v)) + "?="
		}
	}
	return v
}

func endpoint(baseURL string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q is not an http or https address", baseURL)
	}
	if !strings.HasSuffix(u.Path, contract.RouteMCP) {
		u.Path += contract.RouteMCP
	}
	return u.String(), nil
}

func ServeStdio(ctx context.Context, in io.Reader, out io.Writer, baseURL, token string) error {
	target, err := endpoint(baseURL)
	if err != nil {
		return err
	}
	own, err := Alone()
	if err != nil {
		return err
	}
	if token == "" {
		fmt.Fprintln(os.Stderr, "formsocial mcp: no token, so the tools can be listed but not called; "+tokenHelp)
	}
	client := &http.Client{Timeout: bridgeTimeout, Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: bridgeConnect}).DialContext,
		TLSHandshakeTimeout: bridgeConnect,
	}}
	o := &bridgeOut{w: bufio.NewWriter(out)}
	lines := make(chan []byte)
	readErr := make(chan error, 1)
	go func() {
		r := bufio.NewReaderSize(in, 64<<10)
		for {
			raw, err := r.ReadBytes('\n')
			if msg := bytes.TrimSpace(raw); len(msg) > 0 {
				select {
				case lines <- bytes.Clone(msg):
				case <-ctx.Done():
					readErr <- ctx.Err()
					return
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					err = nil
				}
				readErr <- err
				return
			}
		}
	}()
	var wg sync.WaitGroup
	slots := make(chan struct{}, bridgeSlots)
	defer wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErr:
			wg.Wait()
			return err
		case msg := <-lines:
			if len(msg) > bridgeMax {
				fmt.Fprintln(os.Stderr, "formsocial mcp: dropped a message over 4 MB")
				continue
			}
			slots <- struct{}{}
			wg.Add(1)
			go func() {
				defer func() { <-slots; wg.Done() }()
				forward(ctx, client, own, target, token, msg, o)
			}()
		}
	}
}

func forward(ctx context.Context, client *http.Client, own *Service, target, token string, msg []byte, o *bridgeOut) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name string                     `json:"name"`
			URI  string                     `json:"uri"`
			Meta map[string]json.RawMessage `json:"_meta"`
		} `json:"params"`
	}
	if err := json.Unmarshal(msg, &req); err != nil {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": codeParse, "message": "not a JSON-RPC message"}})
		o.line(b)
		return
	}
	if token == "" {
		if b := own.aloneAnswer(ctx, msg); b != nil {
			o.line(b)
			return
		}
		o.fail(req.ID, codeInternal, "FormSocial needs a token for this; "+tokenHelp)
		return
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(msg))
	if err != nil {
		o.fail(req.ID, codeInternal, err.Error())
		return
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "application/json, text/event-stream")
	hr.Header.Set("User-Agent", "formsocial-mcp-bridge")
	hr.Header.Set("Authorization", "Bearer "+token)
	if raw, ok := req.Params.Meta[metaPrefix+"protocolVersion"]; ok {
		var v string
		_ = json.Unmarshal(raw, &v)
		hr.Header.Set("MCP-Protocol-Version", v)
		hr.Header.Set("Mcp-Method", req.Method)
		switch req.Method {
		case "tools/call", "prompts/get":
			hr.Header.Set("Mcp-Name", headerValue(req.Params.Name))
		case "resources/read":
			hr.Header.Set("Mcp-Name", headerValue(req.Params.URI))
		}
	}
	resp, err := client.Do(hr)
	if err != nil {
		if b := own.aloneAnswer(ctx, msg); b != nil {
			o.line(b)
			return
		}
		o.fail(req.ID, codeInternal, "FormSocial is not reachable at "+target+"; open the FormSocial app or run formsocial serve, or set FORMSOCIAL_MCP_URL")
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, bridgeAnswer))
	if err != nil {
		o.fail(req.ID, codeInternal, "the answer from FormSocial was cut off")
		return
	}
	if resp.StatusCode == http.StatusAccepted || len(bytes.TrimSpace(body)) == 0 {
		if resp.StatusCode >= 400 {
			o.fail(req.ID, codeInternal, fmt.Sprintf("FormSocial answered %d", resp.StatusCode))
		}
		return
	}
	if resp.StatusCode == http.StatusUnauthorized {
		fmt.Fprintln(os.Stderr, "formsocial mcp: FormSocial refused the token (401); set FORMSOCIAL_MCP_TOKEN to a token from Settings, Agents")
	}
	var answer map[string]json.RawMessage
	if json.Unmarshal(body, &answer) != nil {
		o.fail(req.ID, codeInternal, fmt.Sprintf("FormSocial answered %d with something that is not JSON", resp.StatusCode))
		return
	}
	if id := answer["id"]; (len(id) == 0 || string(id) == "null") && len(req.ID) > 0 {
		answer["id"] = req.ID
		body, _ = json.Marshal(answer)
	}
	var compact bytes.Buffer
	if json.Compact(&compact, body) != nil {
		o.fail(req.ID, codeInternal, "FormSocial answered with something that is not JSON")
		return
	}
	o.line(compact.Bytes())
}
