package mcp

import (
	"context"
	"encoding/json"
	"io"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
)

var Transports = []string{"http", "stdio"}

var aloneMethods = map[string]bool{
	"server/discover":          true,
	"initialize":               true,
	"ping":                     true,
	"tools/list":               true,
	"prompts/list":             true,
	"resources/list":           true,
	"resources/templates/list": true,
}

func Alone() (*Service, error) {
	return New(&app.Deps{Services: &contract.Services{}})
}

func (s *Service) aloneAnswer(ctx context.Context, msg []byte) []byte {
	var req rpcRequest
	if json.Unmarshal(msg, &req) != nil || len(req.ID) == 0 || string(req.ID) == "null" || !aloneMethods[req.Method] {
		return nil
	}
	var params struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}
	c := &call{nonce: newNonce()}
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if raw, ok := params.Meta[metaPrefix+"protocolVersion"]; ok {
		c.modern = true
		_ = json.Unmarshal(raw, &c.version)
	}
	if c.modern && c.version != Modern {
		supported := append([]string{Modern}, legacyVersions...)
		resp.Error = &rpcError{Code: codeUnsupported, Message: "Unsupported protocol version", Data: map[string]any{"supported": supported, "requested": c.version}}
	} else if result, rerr := s.dispatch(ctx, c, req); rerr != nil {
		resp.Error = rerr
	} else {
		s.finish(c, result)
		resp.Result = result
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return nil
	}
	return b
}

func (s *Service) CheckLine(out io.Writer) error {
	info := s.serverInfo()
	return json.NewEncoder(out).Encode(struct {
		App        any      `json:"app"`
		Version    any      `json:"version"`
		Tools      int      `json:"tools"`
		Transports []string `json:"transports"`
	}{info["name"], info["version"], len(s.tools), Transports})
}
