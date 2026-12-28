package settings

import (
	"net/http"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"os"
)

type module struct{ s *Service }

func Module(s *Service) app.Module { return module{s: s} }

func (module) ID() string { return "settings" }

func secretNameOK(name string) bool {
	if name == contract.SecretElevenLabsKey {
		return true
	}
	return strings.HasPrefix(name, "account.") && len(name) > len("account.")
}

func (m module) Mount(r *httpx.Router, d *app.Deps) error {
	s := m.s
	base := contract.RouteSettings
	auth := d.Services.Auth

	r.Handle("GET "+base, auth.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		vals, err := s.all(req.Context())
		if err != nil {
			return err
		}
		secrets, ends, err := s.secretsSet(req.Context())
		if err != nil {
			return err
		}
		if p := contract.PrincipalFrom(req.Context()); p == nil || p.Role != "owner" {
			ends = nil
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"values": vals, "secrets": secrets, "secrets_last4": ends})
		return nil
	})))

	r.Handle("PUT "+base, auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		var in struct {
			Values map[string]string `json:"values"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		if len(in.Values) == 0 {
			return httpx.Fail(http.StatusBadRequest, "no_values", "send at least one setting to change")
		}
		var bad []string
		for k := range in.Values {
			if !allowed[k] {
				bad = append(bad, k)
			}
		}
		if len(bad) > 0 {
			sort.Strings(bad)
			return httpx.Fail(http.StatusBadRequest, "unknown_setting", "these settings are not known: "+strings.Join(bad, ", "))
		}
		if _, ok := in.Values[contract.SettingOutsideAgent]; ok {
			if p := contract.PrincipalFrom(req.Context()); p != nil && p.Via != "session" && p.Via != "tab" {
				return httpx.Fail(http.StatusForbidden, "person_only", "A person has to change what outside agents may do, in Settings, Agents.")
			}
		}
		if err := s.setMany(req.Context(), in.Values); err != nil {
			return err
		}
		vals, err := s.all(req.Context())
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"values": vals})
		return nil
	})))

	r.Handle("PUT "+base+"/secrets/{name}", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		name := req.PathValue("name")
		if !secretNameOK(name) {
			return httpx.Fail(http.StatusBadRequest, "unknown_secret", "this secret name is not known")
		}
		var in struct {
			Value string `json:"value"`
		}
		if err := httpx.Decode(w, req, &in); err != nil {
			return err
		}
		v := strings.TrimSpace(in.Value)
		if v == "" {
			return httpx.Fail(http.StatusBadRequest, "empty_value", "paste the value first; it cannot be empty")
		}
		if err := d.Services.Secrets.Put(req.Context(), name, v); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"name": name, "set": true})
		return nil
	})))

	r.Handle("DELETE "+base+"/secrets/{name}", auth.RequireOwner(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		name := req.PathValue("name")
		if !secretNameOK(name) {
			return httpx.Fail(http.StatusBadRequest, "unknown_secret", "this secret name is not known")
		}
		if err := d.Services.Secrets.Delete(req.Context(), name); err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"name": name, "set": false})
		return nil
	})))

	r.Handle("GET "+base+"/environment", auth.Require(httpx.Wrap(d.Log, func(w http.ResponseWriter, req *http.Request) error {
		items := make([]map[string]any, 0, len(config.Vars))
		for _, v := range config.Vars {
			val := strings.TrimSpace(os.Getenv(v.Name))
			item := map[string]any{"name": v.Name, "help": v.Help, "set": val != "", "secret": v.Secret}
			if !v.Secret {
				item["value"] = val
			}
			items = append(items, item)
		}
		keys := map[string]string{"store": "none", "backend": ""}
		if kept, ok := d.Services.Secrets.(interface{ Where() map[string]string }); ok {
			keys = kept.Where()
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "keys": keys})
		return nil
	})))
	return nil
}
