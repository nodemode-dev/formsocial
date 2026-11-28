package post

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const xIntent = "https://x.com/intent/tweet"

type variantBody struct {
	Rev         int     `json:"rev"`
	Platform    *string `json:"platform,omitempty"`
	Label       *string `json:"label,omitempty"`
	Body        *string `json:"body,omitempty"`
	Link        *string `json:"link,omitempty"`
	AssetID     *string `json:"asset_id,omitempty"`
	Status      *string `json:"status,omitempty"`
	RemoteID    *string `json:"remote_id,omitempty"`
	RemoteURL   *string `json:"remote_url,omitempty"`
	PublishedAt *int64  `json:"published_at,omitempty"`
	Position    *int    `json:"position,omitempty"`
}

func (b variantBody) onto(v contract.Variant) contract.Variant {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&v.Platform, b.Platform)
	set(&v.Label, b.Label)
	set(&v.Body, b.Body)
	set(&v.Link, b.Link)
	set(&v.AssetID, b.AssetID)
	set(&v.Status, b.Status)
	set(&v.RemoteID, b.RemoteID)
	set(&v.RemoteURL, b.RemoteURL)
	if b.PublishedAt != nil {
		v.PublishedAt = *b.PublishedAt
	}
	if b.Position != nil {
		v.Position = *b.Position
	}
	v.Rev = b.Rev
	return v
}

type attachBody struct {
	AssetID  string `json:"asset_id"`
	Role     string `json:"role"`
	Position *int   `json:"position,omitempty"`
}

func queryEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func ComposeX(body, link string) string {
	link = strings.TrimSpace(link)
	q := "text=" + queryEscape(body)
	if link != "" && !strings.Contains(body, link) {
		q += "&url=" + queryEscape(link)
	}
	return xIntent + "?" + q
}

func (s *Service) mountParts(r *httpx.Router) {
	s.handle(r, "POST "+base+"/{id}/variants", func(w http.ResponseWriter, req *http.Request) error {
		var b variantBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		v := b.onto(contract.Variant{PostID: req.PathValue("id")})
		v.Rev = 0
		out, err := s.SaveVariant(req.Context(), v)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, out)
		return nil
	})
	s.handle(r, "PUT "+base+"/{id}/variants/{vid}", func(w http.ResponseWriter, req *http.Request) error {
		var b variantBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		cur, err := s.Variant(req.Context(), req.PathValue("vid"))
		if err != nil {
			return err
		}
		if cur.PostID != req.PathValue("id") {
			return errNoVariant
		}
		out, err := s.SaveVariant(req.Context(), b.onto(cur))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, out)
		return nil
	})
	s.handle(r, "DELETE "+base+"/{id}/variants/{vid}", func(w http.ResponseWriter, req *http.Request) error {
		cur, err := s.Variant(req.Context(), req.PathValue("vid"))
		if err != nil {
			return err
		}
		if cur.PostID != req.PathValue("id") {
			return errNoVariant
		}
		if err := s.DeleteVariant(req.Context(), cur.ID); err != nil {
			return err
		}
		ok(w)
		return nil
	})
	s.handle(r, "POST "+base+"/{id}/variants/order", func(w http.ResponseWriter, req *http.Request) error {
		var b struct {
			IDs []string `json:"ids"`
		}
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		list, err := s.ReorderVariants(req.Context(), req.PathValue("id"), b.IDs)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"variants": list})
		return nil
	})
	s.handle(r, "POST "+base+"/{id}/assets", func(w http.ResponseWriter, req *http.Request) error {
		var b attachBody
		if err := httpx.Decode(w, req, &b); err != nil {
			return err
		}
		pos := -1
		if b.Position != nil {
			pos = max(*b.Position, 0)
		}
		id := req.PathValue("id")
		if err := s.AttachAsset(req.Context(), id, strings.TrimSpace(b.AssetID), b.Role, pos); err != nil {
			return err
		}
		list, err := s.assets(req.Context(), id)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"assets": list})
		return nil
	})
	s.handle(r, "DELETE "+base+"/{id}/assets/{asset}", func(w http.ResponseWriter, req *http.Request) error {
		if err := s.DetachAsset(req.Context(), req.PathValue("id"), req.PathValue("asset")); err != nil {
			return err
		}
		ok(w)
		return nil
	})
	s.handle(r, "GET "+base+"/{id}/compose/x", func(w http.ResponseWriter, req *http.Request) error {
		vid := req.URL.Query().Get("variant")
		if vid == "" {
			return httpx.Fail(http.StatusBadRequest, "variant_needed", "Say which X version to open, with ?variant= and its id.")
		}
		v, err := s.Variant(req.Context(), vid)
		if err != nil {
			return err
		}
		if v.PostID != req.PathValue("id") {
			return errNoVariant
		}
		if v.Platform != "x" {
			return httpx.Fail(http.StatusBadRequest, "not_x", "That version is not for X. Pick the X version of this post.")
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"url": ComposeX(v.Body, v.Link)})
		return nil
	})
}
