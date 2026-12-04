// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// uptimeHealth reads the container uptime samples the metrics collector writes.
// It is read-only, and the only reader of those tables outside their writer.
type uptimeHealth struct{ db *sql.DB }

// NewUptimeHealth returns the HealthSource a page reads its targets' history from.
func NewUptimeHealth(db *sql.DB) HealthSource { return uptimeHealth{db: db} }

// matchClause selects the samples of one target: every container of a compose
// project for a stack, or the containers carrying a name for a container.
func matchClause(t Target) (string, []any) {
	if t.Kind == KindStack {
		prefix := "compose:" + t.Ref + "/"
		return "substr(container_key, 1, ?) = ?", []any{len(prefix), prefix}
	}
	return "(container_name = ? OR container_key = ?)", []any{t.Ref, "name:" + t.Ref}
}

// Health reads the daily rollup for finished days and the raw samples for the
// recent ones, taking the larger count where both cover a day, and the latest
// sample of each container for the current state.
func (s uptimeHealth) Health(ctx context.Context, targets []Target, days int, now time.Time) ([]TargetHealth, error) {
	out := make([]TargetHealth, 0, len(targets))
	since := now.UTC().AddDate(0, 0, -(days - 1))
	sinceDay, sinceStamp := since.Format("2006-01-02"), time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	for _, t := range targets {
		where, args := matchClause(t)
		merged := map[string]DaySample{}
		put := func(d DaySample) {
			if cur, ok := merged[d.Date]; !ok || d.Samples > cur.Samples {
				merged[d.Date] = d
			}
		}
		if err := s.collect(ctx, `SELECT day, SUM(samples), SUM(running_samples), SUM(unhealthy_samples) FROM container_uptime_daily
			WHERE environment_id = ? AND day >= ? AND `+where+` GROUP BY day LIMIT 400`, // SQL identifier: where is a fixed clause from matchClause, every value is bound
			append([]any{t.EnvironmentID, sinceDay}, args...), put); err != nil {
			return nil, err
		}
		if err := s.collect(ctx, `SELECT substr(sampled_at, 1, 10), COUNT(*), SUM(running), SUM(CASE WHEN health = 'unhealthy' THEN 1 ELSE 0 END) FROM container_state_samples
			WHERE environment_id = ? AND sampled_at >= ? AND `+where+` GROUP BY substr(sampled_at, 1, 10) LIMIT 400`, // SQL identifier: where is a fixed clause from matchClause, every value is bound
			append([]any{t.EnvironmentID, sinceStamp}, args...), put); err != nil {
			return nil, err
		}
		h := TargetHealth{Index: t.Index, Days: make([]DaySample, 0, len(merged))}
		for _, d := range merged {
			h.Days = append(h.Days, d)
		}
		sort.Slice(h.Days, func(i, j int) bool { return h.Days[i].Date < h.Days[j].Date })
		cur, err := s.current(ctx, t, where, args, now)
		if err != nil {
			return nil, err
		}
		h.Current = cur
		out = append(out, h)
	}
	return out, nil
}

func (s uptimeHealth) collect(ctx context.Context, query string, args []any, put func(DaySample)) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("reading uptime samples: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var d DaySample
		if err := rows.Scan(&d.Date, &d.Samples, &d.Running, &d.Unhealthy); err != nil {
			return fmt.Errorf("scanning uptime samples: %w", err)
		}
		put(d)
	}
	return rows.Err()
}

// current reads the newest sample of every matching container from the last ten
// minutes; older data is unknown, not healthy.
func (s uptimeHealth) current(ctx context.Context, t Target, where string, args []any, now time.Time) (string, error) {
	cutoff := now.UTC().Add(-10 * time.Minute).Format(time.RFC3339)
	query := `SELECT container_id, running, COALESCE(health, ''), sampled_at FROM container_state_samples WHERE environment_id = ? AND sampled_at >= ? AND ` + where + ` ORDER BY sampled_at DESC LIMIT 1000` // SQL identifier: where is a fixed clause from matchClause, every value is bound
	rows, err := s.db.QueryContext(ctx, query, append([]any{t.EnvironmentID, cutoff}, args...)...)
	if err != nil {
		return "", fmt.Errorf("reading current state: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	seen := map[string]bool{}
	var total, down, unhealthy int
	for rows.Next() {
		var id, health, at string
		var running int
		if err := rows.Scan(&id, &running, &health, &at); err != nil {
			return "", fmt.Errorf("scanning current state: %w", err)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		total++
		if running == 0 {
			down++
		} else if health == "unhealthy" {
			unhealthy++
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("reading current state: %w", err)
	}
	switch {
	case total == 0:
		return "unknown", nil
	case down == total:
		return "down", nil
	case down > 0 || unhealthy > 0:
		return "degraded", nil
	default:
		return "up", nil
	}
}
