package voice

import (
	"context"
	"time"
)

type kindUsage struct {
	Kind  string `json:"kind"`
	Today int64  `json:"today"`
	Month int64  `json:"month"`
}

type usage struct {
	Today      int64       `json:"today"`
	Month      int64       `json:"month"`
	Kinds      []kindUsage `json:"kinds"`
	DayStart   int64       `json:"day_start"`
	MonthStart int64       `json:"month_start"`
}

func (s *Service) usage(ctx context.Context) (usage, error) {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).UnixMilli()
	u := usage{Kinds: []kindUsage{}, DayStart: day, MonthStart: month}
	rows, err := s.d.Store.Read.QueryContext(ctx, `SELECT kind, COALESCE(SUM(CASE WHEN created_at >= ? THEN credits ELSE 0 END), 0), COALESCE(SUM(credits), 0) FROM usage_ledger WHERE provider = ? AND created_at >= ? GROUP BY kind ORDER BY kind`, day, provider, month)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var k kindUsage
		if err := rows.Scan(&k.Kind, &k.Today, &k.Month); err != nil {
			return u, err
		}
		u.Today += k.Today
		u.Month += k.Month
		u.Kinds = append(u.Kinds, k)
	}
	return u, rows.Err()
}
