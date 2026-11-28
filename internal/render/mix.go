package render

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const (
	defaultDuckDB  = -12
	defaultLUFS    = -14
	defaultPeakDB  = -1
	musicGainDB    = -8
	musicFadeOutMS = 800
)

func (s *Service) savedMix(ctx context.Context, postID string) (contract.Mix, bool, error) {
	var m contract.Mix
	var script sql.NullString
	var layers string
	err := s.d.Store.Read.QueryRowContext(ctx, `SELECT id, post_id, script_id, layers, duck_db, target_lufs, peak_db, rev FROM mixes WHERE post_id = ? ORDER BY updated_at DESC LIMIT 1`, postID).
		Scan(&m.ID, &m.PostID, &script, &layers, &m.DuckDB, &m.TargetLUFS, &m.PeakDB, &m.Rev)
	if errors.Is(err, sql.ErrNoRows) {
		return contract.Mix{}, false, nil
	}
	if err != nil {
		return contract.Mix{}, false, err
	}
	m.ScriptID = script.String
	if err := json.Unmarshal([]byte(layers), &m.Layers); err != nil {
		return contract.Mix{}, false, err
	}
	if m.Layers == nil {
		m.Layers = []contract.MixLayer{}
	}
	return m, true, nil
}

func (s *Service) Mix(ctx context.Context, postID string) (contract.Mix, error) {
	if _, err := s.d.Services.Posts.Get(ctx, postID); err != nil {
		return contract.Mix{}, err
	}
	m, ok, err := s.savedMix(ctx, postID)
	if err != nil || ok {
		return m, err
	}
	return s.defaultMix(ctx, postID)
}

func usable(t contract.Take) bool {
	return t.AssetID != "" && t.Status != "rejected" && t.Status != "failed" && t.Status != "pending"
}

func (s *Service) defaultMix(ctx context.Context, postID string) (contract.Mix, error) {
	m := contract.Mix{PostID: postID, Layers: []contract.MixLayer{}, DuckDB: defaultDuckDB, TargetLUFS: defaultLUFS, PeakDB: defaultPeakDB}
	scripts, err := s.d.Services.Scripts.ForPost(ctx, postID)
	if err != nil {
		return m, err
	}
	for _, sc := range scripts {
		var layers []contract.MixLayer
		for _, b := range sc.Beats {
			if b.TakeID == "" {
				continue
			}
			t, err := s.d.Services.Voice.Take(ctx, b.TakeID)
			if err != nil || !usable(t) {
				continue
			}
			layers = append(layers, contract.MixLayer{TakeID: t.ID, Kind: "voice", StartMS: b.StartMS})
		}
		if len(layers) > 0 {
			m.ScriptID = sc.ID
			m.Layers = append(m.Layers, layers...)
			break
		}
	}
	music, err := s.d.Services.Voice.Takes(ctx, "", postID, "music")
	if err != nil {
		return m, err
	}
	for _, t := range music {
		if t.Status == "chosen" && t.AssetID != "" {
			m.Layers = append(m.Layers, contract.MixLayer{TakeID: t.ID, Kind: "music", GainDB: musicGainDB, FadeOut: musicFadeOutMS, Duck: true, Loop: true})
		}
	}
	sfx, err := s.d.Services.Voice.Takes(ctx, "", postID, "sfx")
	if err != nil {
		return m, err
	}
	for _, t := range sfx {
		if t.Status == "chosen" && t.AssetID != "" {
			m.Layers = append(m.Layers, contract.MixLayer{TakeID: t.ID, Kind: "sfx"})
		}
	}
	return m, nil
}

func bad(msg string) error { return httpx.Fail(http.StatusBadRequest, "bad_mix", msg) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (s *Service) checkMix(ctx context.Context, m contract.Mix) error {
	if !finite(m.DuckDB) || m.DuckDB > 0 || m.DuckDB < -40 {
		return bad("Ducking must be between -40 dB and 0 dB.")
	}
	if !finite(m.TargetLUFS) || m.TargetLUFS < -40 || m.TargetLUFS > -5 {
		return bad("The loudness target must be between -40 and -5 LUFS. -14 suits most social platforms.")
	}
	if !finite(m.PeakDB) || m.PeakDB < -9 || m.PeakDB > 0 {
		return bad("The peak ceiling must be between -9 dB and 0 dB. -1 is usual.")
	}
	if len(m.Layers) > 64 {
		return bad("A mix can hold at most 64 layers.")
	}
	for _, l := range m.Layers {
		switch l.Kind {
		case "voice", "sfx", "music":
		default:
			return bad("Each layer must be a voice, sfx or music take.")
		}
		if l.StartMS < 0 || l.StartMS > 3_600_000 || l.FadeIn < 0 || l.FadeOut < 0 || l.FadeIn > 600_000 || l.FadeOut > 600_000 {
			return bad("Layer start times and fades must be zero or more, and under an hour.")
		}
		if !finite(l.GainDB) || l.GainDB < -60 || l.GainDB > 12 {
			return bad("Layer gain must be between -60 dB and +12 dB.")
		}
		t, err := s.d.Services.Voice.Take(ctx, l.TakeID)
		if err != nil {
			return bad("One of the layers names a take that does not exist. Reload the mix and try again.")
		}
		if t.AssetID == "" {
			return bad("One of the layers names a take that has no audio yet.")
		}
	}
	return nil
}

func (s *Service) SaveMix(ctx context.Context, m contract.Mix) (contract.Mix, error) {
	if _, err := s.d.Services.Posts.Get(ctx, m.PostID); err != nil {
		return contract.Mix{}, err
	}
	if m.Layers == nil {
		m.Layers = []contract.MixLayer{}
	}
	if err := s.checkMix(ctx, m); err != nil {
		return contract.Mix{}, err
	}
	layers, err := json.Marshal(m.Layers)
	if err != nil {
		return contract.Mix{}, err
	}
	var script any
	if m.ScriptID != "" {
		sc, err := s.d.Services.Scripts.Get(ctx, m.ScriptID)
		if err != nil || sc.PostID != m.PostID {
			return contract.Mix{}, bad("The mix names a script that does not belong to this post.")
		}
		script = m.ScriptID
	}
	current, ok, err := s.savedMix(ctx, m.PostID)
	if err != nil {
		return contract.Mix{}, err
	}
	now := store.Now()
	if !ok {
		if m.Rev > 1 {
			return contract.Mix{}, stale()
		}
		m.ID, m.Rev = store.NewID(), 1
		_, err = s.d.Store.Write.ExecContext(ctx, `INSERT INTO mixes (id, post_id, script_id, layers, duck_db, target_lufs, peak_db, rev, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?)`,
			m.ID, m.PostID, script, string(layers), m.DuckDB, m.TargetLUFS, m.PeakDB, now)
		return m, err
	}
	if m.Rev != current.Rev || (m.ID != "" && m.ID != current.ID) {
		return contract.Mix{}, stale()
	}
	res, err := s.d.Store.Write.ExecContext(ctx, `UPDATE mixes SET script_id = ?, layers = ?, duck_db = ?, target_lufs = ?, peak_db = ?, rev = rev + 1, updated_at = ? WHERE id = ? AND rev = ?`,
		script, string(layers), m.DuckDB, m.TargetLUFS, m.PeakDB, now, current.ID, m.Rev)
	if err != nil {
		return contract.Mix{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.Mix{}, stale()
	}
	m.ID, m.Rev = current.ID, m.Rev+1
	return m, nil
}

func stale() error {
	return httpx.Fail(http.StatusConflict, "stale", "Someone changed this mix since you opened it. Reload it and make your change again.")
}
