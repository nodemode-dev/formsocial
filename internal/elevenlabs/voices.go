package elevenlabs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	voicePageSize = 100
	maxVoicePages = 50
)

type voiceBody struct {
	VoiceID    string                  `json:"voice_id"`
	Name       string                  `json:"name"`
	Category   string                  `json:"category"`
	Labels     map[string]any          `json:"labels"`
	PreviewURL *string                 `json:"preview_url"`
	Settings   *contract.VoiceSettings `json:"settings"`
}

type voicePage struct {
	Voices        []voiceBody `json:"voices"`
	HasMore       bool        `json:"has_more"`
	NextPageToken *string     `json:"next_page_token"`
}

func categoryRank(c string) int {
	switch c {
	case "generated":
		return 0
	case "cloned":
		return 1
	case "professional":
		return 2
	case "premade":
		return 4
	default:
		return 3
	}
}

func (s *Service) Voices(ctx context.Context, refresh bool) ([]contract.Voice, error) {
	if !refresh {
		list, fetched, err := s.cachedVoices(ctx)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 && (store.Now()-fetched < cacheLife.Milliseconds() || !s.Configured(ctx)) {
			return list, nil
		}
		if !s.Configured(ctx) {
			return []contract.Voice{}, nil
		}
		fresh, err := s.fetchVoices(ctx)
		if err != nil {
			if len(list) > 0 {
				s.d.Log.Warn("could not refresh ElevenLabs voices; showing the saved list", "err", err.Error())
				return list, nil
			}
			return nil, err
		}
		return fresh, nil
	}
	return s.fetchVoices(ctx)
}

func (s *Service) fetchVoices(ctx context.Context) ([]contract.Voice, error) {
	seen := map[string]bool{}
	var all []contract.Voice
	for _, vt := range []string{"non-default", "default"} {
		token := ""
		for page := 0; page < maxVoicePages; page++ {
			q := url.Values{}
			q.Set("page_size", fmt.Sprint(voicePageSize))
			q.Set("voice_type", vt)
			q.Set("include_total_count", "false")
			if token != "" {
				q.Set("next_page_token", token)
			}
			rep, err := s.call(ctx, http.MethodGet, "/v2/voices", q, nil)
			if err != nil {
				return nil, err
			}
			var p voicePage
			if err := decode(rep, &p); err != nil {
				return nil, err
			}
			for _, v := range p.Voices {
				if v.VoiceID == "" || seen[v.VoiceID] {
					continue
				}
				seen[v.VoiceID] = true
				all = append(all, toVoice(v))
			}
			if !p.HasMore || p.NextPageToken == nil || *p.NextPageToken == "" {
				break
			}
			token = *p.NextPageToken
		}
	}
	if err := s.saveVoices(ctx, all); err != nil {
		return nil, err
	}
	list, _, err := s.cachedVoices(ctx)
	return list, err
}

func toVoice(v voiceBody) contract.Voice {
	out := contract.Voice{ID: v.VoiceID, Name: v.Name, Category: v.Category, Labels: map[string]string{}}
	for k, val := range v.Labels {
		switch t := val.(type) {
		case string:
			out.Labels[k] = t
		case nil:
		default:
			b, _ := json.Marshal(t)
			out.Labels[k] = string(b)
		}
	}
	if v.PreviewURL != nil {
		out.PreviewURL = *v.PreviewURL
	}
	if v.Settings != nil {
		out.Settings = *v.Settings
	}
	return out
}

func (s *Service) saveVoices(ctx context.Context, list []contract.Voice) error {
	now := store.Now()
	return s.d.Store.Tx(ctx, func(tx *sql.Tx) error {
		for _, v := range list {
			labels, err := json.Marshal(v.Labels)
			if err != nil {
				return err
			}
			settings, err := json.Marshal(v.Settings)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO voices (id, name, category, labels, preview_url, settings, favourite, fetched_at)
				VALUES (?, ?, ?, ?, ?, ?, 0, ?)
				ON CONFLICT(id) DO UPDATE SET name = excluded.name, category = excluded.category, labels = excluded.labels,
				preview_url = excluded.preview_url, settings = excluded.settings, fetched_at = excluded.fetched_at`,
				v.ID, v.Name, v.Category, string(labels), v.PreviewURL, string(settings), now)
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM voices WHERE fetched_at < ?`, now)
		return err
	})
}

func (s *Service) cachedVoices(ctx context.Context) ([]contract.Voice, int64, error) {
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT id, name, category, labels, preview_url, settings, favourite, fetched_at FROM voices`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := []contract.Voice{}
	var newest int64
	for rows.Next() {
		v, fetched, err := scanVoice(rows)
		if err != nil {
			return nil, 0, err
		}
		if fetched > newest {
			newest = fetched
		}
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := categoryRank(list[i].Category), categoryRank(list[j].Category)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	return list, newest, nil
}

func scanVoice(row interface{ Scan(...any) error }) (contract.Voice, int64, error) {
	var v contract.Voice
	var labels, settings string
	var fav int
	var fetched int64
	if err := row.Scan(&v.ID, &v.Name, &v.Category, &labels, &v.PreviewURL, &settings, &fav, &fetched); err != nil {
		return v, 0, err
	}
	v.Labels = map[string]string{}
	_ = json.Unmarshal([]byte(labels), &v.Labels)
	_ = json.Unmarshal([]byte(settings), &v.Settings)
	v.Favourite = fav != 0
	return v, fetched, nil
}

func (s *Service) SetFavourite(ctx context.Context, id string, favourite bool) (contract.Voice, error) {
	flag := 0
	if favourite {
		flag = 1
	}
	res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE voices SET favourite = ? WHERE id = ?`, flag, id)
	if err != nil {
		return contract.Voice{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.Voice{}, httpx.Fail(http.StatusNotFound, "voice_not_found", "That voice is not in the saved list. Refresh the voices and try again.")
	}
	row := s.d.Store.Read.QueryRowContext(ctx, `SELECT id, name, category, labels, preview_url, settings, favourite, fetched_at FROM voices WHERE id = ?`, id)
	v, _, err := scanVoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return contract.Voice{}, httpx.Fail(http.StatusNotFound, "voice_not_found", "That voice is not in the saved list. Refresh the voices and try again.")
	}
	return v, err
}
