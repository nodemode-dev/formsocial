package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"unicode/utf8"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

type scriptPayload struct {
	ScriptID string               `json:"script_id"`
	Options  contract.TakeOptions `json:"options"`
	Replace  bool                 `json:"replace,omitempty"`
}

type newTake struct {
	BeatID   string `json:"beat_id"`
	Position int    `json:"position"`
	TakeID   string `json:"take_id"`
	Chosen   bool   `json:"chosen"`
}

type failedBeat struct {
	BeatID   string `json:"beat_id"`
	Position int    `json:"position"`
	Note     string `json:"note"`
}

type scriptResult struct {
	ScriptID string        `json:"script_id"`
	Beats    []beatOutcome `json:"beats"`
	Made     int           `json:"made"`
	Failed   []failedBeat  `json:"failed"`
	Chosen   bool          `json:"chosen"`
	Replace  bool          `json:"replace"`
	New      []newTake     `json:"new_takes"`
	Note     string        `json:"note"`
}

func estimate(sc contract.Script) (lines, chars int) {
	for _, b := range sc.Beats {
		if spoken(b.Line) {
			lines++
			chars += utf8.RuneCountInString(b.Line)
		}
	}
	return lines, chars
}

func (s *Service) creditGuard(ctx context.Context, need int) error {
	sub, err := s.svc().Speech.Subscription(ctx)
	if err != nil {
		return err
	}
	if sub.CreditsLeft < int64(need) {
		return httpx.Fail(http.StatusConflict, "low_credits", fmt.Sprintf("This needs about %d credits, but your ElevenLabs plan has %d left. Wait for the reset or add credits, then try again.", need, sub.CreditsLeft))
	}
	return nil
}

func (s *Service) GenerateScript(ctx context.Context, scriptID string, opt contract.TakeOptions) (contract.Job, error) {
	return s.generateScript(ctx, scriptID, opt, false)
}

func (s *Service) generateScript(ctx context.Context, scriptID string, opt contract.TakeOptions, replace bool) (contract.Job, error) {
	if err := s.ready(ctx); err != nil {
		return contract.Job{}, err
	}
	scs, err := s.scripts()
	if err != nil {
		return contract.Job{}, err
	}
	sc, err := scs.Get(ctx, scriptID)
	if err != nil {
		return contract.Job{}, err
	}
	if _, err := s.voiceFor(ctx, opt, sc); err != nil {
		return contract.Job{}, err
	}
	if err := checkSettings(opt.Settings); err != nil {
		return contract.Job{}, err
	}
	lines, chars := estimate(sc)
	if lines == 0 {
		return contract.Job{}, httpx.Fail(http.StatusConflict, "no_lines", "This script has no lines to read. Add a line to a beat first.")
	}
	if err := s.creditGuard(ctx, chars); err != nil {
		return contract.Job{}, err
	}
	return s.svc().Jobs.Enqueue(ctx, KindScript, scriptPayload{ScriptID: scriptID, Options: opt, Replace: replace})
}

func (s *Service) runScript(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var p scriptPayload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil, err
	}
	scs, err := s.scripts()
	if err != nil {
		return nil, err
	}
	sc, err := scs.Get(ctx, p.ScriptID)
	if err != nil {
		return nil, err
	}
	var todo []contract.Beat
	pickedBefore := false
	for _, b := range ordered(sc.Beats) {
		if spoken(b.Line) {
			todo = append(todo, b)
			if b.TakeID != "" {
				pickedBefore = true
			}
		}
	}
	var chosenCount int
	if err := s.d.Store.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM takes WHERE script_id = ? AND kind = 'voice' AND status = 'chosen'`, sc.ID).Scan(&chosenCount); err != nil {
		return nil, err
	}
	if chosenCount > 0 {
		pickedBefore = true
	}
	res := scriptResult{ScriptID: sc.ID, Beats: []beatOutcome{}, Failed: []failedBeat{}}
	var prevIDs []string
	var made []beatOutcome
	for i, b := range todo {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		report(float64(i)/float64(len(todo)), fmt.Sprintf("Reading beat %d of %d.", i+1, len(todo)))
		out, err := s.voiceBeat(ctx, sc, b, p.Options, prevIDs)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			out.Failed = true
			out.Note = fmt.Sprintf("Beat %d failed: %s", b.Position, failText(err))
			res.Failed = append(res.Failed, failedBeat{BeatID: b.ID, Position: b.Position, Note: out.Note})
			res.Beats = append(res.Beats, out)
			continue
		}
		res.Beats = append(res.Beats, out)
		if out.Take != nil && out.Take.Status == "ready" {
			made = append(made, out)
			prevIDs = append(prevIDs, out.Take.RequestID)
			if len(prevIDs) > stitchMaxIDs {
				prevIDs = prevIDs[len(prevIDs)-stitchMaxIDs:]
			}
		}
	}
	res.Made = len(made)
	res.Replace = p.Replace
	if p.Replace {
		for i := range made {
			if err := s.Choose(ctx, made[i].Take.ID); err != nil {
				return nil, err
			}
			made[i].Take.Status = "chosen"
		}
		res.Chosen = len(made) > 0 && len(made) == len(todo)
	} else if len(made) == len(todo) && !pickedBefore {
		for i := range made {
			t := made[i].Take
			if _, err := s.d.Store.Write.ExecContext(ctx, `UPDATE takes SET status = 'chosen' WHERE id = ?`, t.ID); err != nil {
				return nil, err
			}
			if err := scs.SetBeatTake(ctx, t.BeatID, t.ID); err != nil {
				return nil, err
			}
			t.Status = "chosen"
			s.publish(*t)
		}
		if err := scs.SetStatus(ctx, sc.ID, "voiced"); err != nil {
			return nil, err
		}
		res.Chosen = true
	}
	res.New = []newTake{}
	for _, m := range made {
		res.New = append(res.New, newTake{BeatID: m.BeatID, Position: m.Position, TakeID: m.Take.ID, Chosen: m.Take.Status == "chosen"})
	}
	switch {
	case len(res.Failed) > 0 && p.Replace:
		res.Note = fmt.Sprintf("%d of %d beats are ready and now use their new take. %d failed; try those again.", len(made), len(todo), len(res.Failed))
	case len(res.Failed) > 0:
		res.Note = fmt.Sprintf("%d of %d beats are ready. %d failed; try those again.", len(made), len(todo), len(res.Failed))
	case p.Replace:
		res.Note = fmt.Sprintf("All %d beats have a new take, and each new take is now the chosen one.", len(made))
	case res.Chosen:
		res.Note = fmt.Sprintf("All %d beats are ready and chosen. The script is voiced.", len(made))
	default:
		res.Note = fmt.Sprintf("All %d beats have a new take. Your earlier choices were kept.", len(made))
	}
	report(1, res.Note)
	return res, nil
}
