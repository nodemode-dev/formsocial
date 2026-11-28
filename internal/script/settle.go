package script

import (
	"context"
	"database/sql"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type beatSound struct {
	start, end int64
	line, take string
}

func soundOf(beats []contract.Beat) map[string]beatSound {
	out := make(map[string]beatSound, len(beats))
	for _, b := range beats {
		out[b.ID] = beatSound{start: b.StartMS, end: b.EndMS, line: strings.TrimSpace(b.Line), take: b.TakeID}
	}
	return out
}

func soundChanged(old, now []contract.Beat) bool {
	a, b := soundOf(old), soundOf(now)
	if len(a) != len(b) {
		return true
	}
	for id, x := range a {
		if y, ok := b[id]; !ok || x != y {
			return true
		}
	}
	return false
}

func settledStatus(current string, beats []contract.Beat) string {
	spoken, chosen := 0, 0
	for _, b := range beats {
		if t := strings.TrimSpace(b.Line); t == "" || strings.EqualFold(t, "(no VO)") {
			continue
		}
		spoken++
		if b.TakeID != "" {
			chosen++
		}
	}
	if spoken > 0 && chosen == spoken {
		return "voiced"
	}
	if current == "approved" {
		return "approved"
	}
	return "proposed"
}

func settleAfter(ctx context.Context, tx *sql.Tx, scriptID string, old []contract.Beat) error {
	now, err := loadBeats(ctx, tx, scriptID)
	if err != nil {
		return err
	}
	if !soundChanged(old, now) {
		return nil
	}
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM scripts WHERE id = ?`, scriptID).Scan(&current); err != nil {
		return err
	}
	next := settledStatus(current, now)
	if next == current {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE scripts SET status = ? WHERE id = ?`, next, scriptID)
	return err
}
