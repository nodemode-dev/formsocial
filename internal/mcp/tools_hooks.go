package mcp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) hookSvc() (contract.Hooks, error) {
	if v := s.d.Services.Hooks; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func init() {
	toolGroup(4, (*Service).registerHooksRead)
	toolGroup(5, (*Service).registerHooksWrite)
}

func (s *Service) registerHooksRead() {
	s.add(&Tool{Name: "hooks_list", Title: "List hooks", ReadOnly: true,
		Description: "Outbound hooks (FormSocial calls a web address when something happens) and inbound hooks (something else calls FormSocial), each with name, events, whether it is on, recent failures and when it was last seen. Shows only whether a secret is set, never the secret.",
		Handler:     s.hooksList})
}

func (s *Service) registerHooksWrite() {
	s.add(&Tool{Name: "hook_send_test", Title: "Send a test to a hook", Owner: true,
		Description: "Owner only. Sends a test event to one outbound hook and returns the delivery (state, status code, error). The receiver gets a real request, so use it only when the person asked to test a hook.",
		Props: map[string]any{
			"hook_id": str("Outbound hook id from hooks_list"), "event": str("Event name to send; default hook.test"),
		}, Required: []string{"hook_id"}, Handler: s.hookSendTest})
	s.add(&Tool{Name: "hook_create", Title: "Add an outbound hook", Owner: true,
		Description: "Owner only. Adds an outbound hook: FormSocial will call the address with a signed request when any of the events happen. Events are post.created, post.status, review.requested, review.decided, render.ready, publication.done, publication.failed, run.finished and hook.received, or * for all; an unknown name is refused. Returns the hook and its signing secret. The secret is shown only this once, so give it to the person straight away and do not store it anywhere else. Private and local addresses are refused unless the person allowed them in Settings, Publishing.",
		Props: map[string]any{
			"name": str("A short name for the hook"), "url": str("The https address to call"),
			"events": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Event names, or [\"*\"] for all"},
		}, Required: []string{"name", "url", "events"}, Handler: s.hookCreate})
}

func (s *Service) hookCreate(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		Name   string   `json:"name"`
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the hook name", in.Name); err != nil {
		return nil, "", err
	}
	if err := need("the address", in.URL); err != nil {
		return nil, "", err
	}
	svc, err := s.hookSvc()
	if err != nil {
		return nil, "", err
	}
	maker, ok := svc.(interface {
		CreateOutbound(context.Context, string, string, []string) (contract.HookOut, string, error)
	})
	if !ok {
		return nil, "", errMissing
	}
	h, secret, err := maker.CreateOutbound(ctx, in.Name, in.URL, in.Events)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"hook": h, "secret": secret}, "Hook " + h.Name + " was added. Its secret is shown only now.", nil
}

func (s *Service) hooksList(ctx context.Context, _ json.RawMessage) (any, string, error) {
	svc, err := s.hookSvc()
	if err != nil {
		return nil, "", err
	}
	out, err := svc.Outbound(ctx)
	if err != nil {
		return nil, "", err
	}
	in, err := svc.Inbound(ctx)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"outbound": orEmpty(out), "inbound": orEmpty(in)},
		plural(len(out), "outbound hook", "outbound hooks") + " and " + plural(len(in), "inbound hook", "inbound hooks") + ".", nil
}

func (s *Service) hookSendTest(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		HookID string `json:"hook_id"`
		Event  string `json:"event"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the hook id", in.HookID); err != nil {
		return nil, "", err
	}
	if in.Event == "" {
		in.Event = "hook.test"
	}
	svc, err := s.hookSvc()
	if err != nil {
		return nil, "", err
	}
	d, err := svc.Send(ctx, in.HookID, in.Event, map[string]any{"test": true, "sent_at": time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"delivery": d}, "Test " + in.Event + " is " + d.State + ".", nil
}
