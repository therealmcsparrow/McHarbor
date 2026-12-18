// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// defaultOlderThanDays is what a schedule uses when none is given; a schedule never
// means "any age", so an omitted value cannot widen a destructive job.
const defaultOlderThanDays = 14

// ErrInvalidCron is returned when a schedule's cron is not a five-field expression.
var ErrInvalidCron = errors.New("invalid cleanup schedule cron")

// ErrUnknownEnvironment is returned when a schedule is saved for an environment that does not exist.
var ErrUnknownEnvironment = errors.New("unknown environment for the cleanup schedule")

// ErrIntervalTooShort is returned when a schedule fires more often than minScheduleInterval.
var ErrIntervalTooShort = errors.New("the cleanup schedule runs more often than every 15 minutes")

// ErrNeverRuns is returned when an enabled schedule has no run time inside the lookahead, for
// example a 31 February, so it would otherwise sit enabled and silent or, worse, fire at once.
var ErrNeverRuns = errors.New("the cleanup schedule never runs")

// minScheduleInterval is the shortest gap a schedule may have between two runs; a cleanup
// lists every image and container, so a tighter loop only adds load.
const minScheduleInterval = 15 * time.Minute

// scheduleProbeRuns is how many consecutive run times shortestGap compares.
const scheduleProbeRuns = 12

// scheduleLookaheadYears is how far the frequency check looks for a run, far enough to
// reach the next leap day (cronspec.Next only looks a year ahead).
const scheduleLookaheadYears = 8

// nextWithin finds the first minute after from that spec matches, looking years ahead. It
// skips whole days whose date fields cannot match, so a sparse cron costs days, not minutes.
func nextWithin(spec string, from time.Time, years int) (time.Time, bool) {
	fields := strings.Fields(spec)
	if len(fields) != 5 {
		return time.Time{}, false
	}
	daySpec := "0 0 " + strings.Join(fields[2:], " ")
	start := from.In(time.Local).Truncate(time.Minute).Add(time.Minute)
	end := start.AddDate(years, 0, 0)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)
	for ; day.Before(end); day = day.AddDate(0, 0, 1) {
		if !cronspec.Matches(daySpec, day) {
			continue
		}
		// Wall-clock times per day, so a DST fall-back day keeps its repeated hour and a
		// spring-forward day skips only the hour that does not exist.
		for h := 0; h < 24; h++ {
			for m := 0; m < 60; m++ {
				c := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.Local)
				if c.Before(start) || c.Hour() != h {
					continue
				}
				if cronspec.Matches(spec, c) {
					return c, true
				}
			}
		}
	}
	return time.Time{}, false
}

// shortestGap is the smallest gap among the next scheduleProbeRuns run times of spec. A spec
// that never fires inside the lookahead has no gap to be too short, so it reports the maximum.
func shortestGap(spec string, from time.Time) time.Duration {
	shortest := time.Duration(1<<63 - 1)
	prev, ok := nextWithin(spec, from, scheduleLookaheadYears)
	if !ok {
		return shortest
	}
	for i := 0; i < scheduleProbeRuns; i++ {
		next, found := nextWithin(spec, prev, scheduleLookaheadYears)
		if !found {
			break
		}
		if gap := next.Sub(prev); gap < shortest {
			shortest = gap
		}
		prev = next
	}
	return shortest
}

// ScheduleInput is what an operator sets on an environment's cleanup schedule.
type ScheduleInput struct {
	Enabled       bool     `json:"enabled"`
	Cron          string   `json:"cron"`
	OlderThanDays int      `json:"olderThanDays"`
	KeepLabels    []string `json:"keepLabels"`
	DanglingOnly  bool     `json:"danglingOnly"`
}

// CleanupResult is what the last run of a schedule did.
type CleanupResult struct {
	Removed    int      `json:"removed"`
	BytesFreed uint64   `json:"bytesFreed"`
	Errors     []string `json:"errors,omitempty"`
	// Error is set when the run failed as a whole, for example the daemon was unreachable.
	Error string `json:"error,omitempty"`
	// Skipped names why a due run did not happen; "maintenance" means the environment was held.
	Skipped string `json:"skipped,omitempty"`
}

// skippedMaintenance is CleanupResult.Skipped for a run held back by environment maintenance.
const skippedMaintenance = "maintenance"

// CleanupSchedule is one environment's scheduled image cleanup.
type CleanupSchedule struct {
	ID            string         `json:"id"`
	EnvironmentID string         `json:"environmentId"`
	Enabled       bool           `json:"enabled"`
	Cron          string         `json:"cron"`
	OlderThanDays int            `json:"olderThanDays"`
	KeepLabels    []string       `json:"keepLabels"`
	DanglingOnly  bool           `json:"danglingOnly"`
	LastRunAt     string         `json:"lastRunAt"`
	LastResult    *CleanupResult `json:"lastResult"`
	NextRunAt     string         `json:"nextRunAt"`
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
}

// options is the prune a run of this schedule performs.
func (s CleanupSchedule) options() PruneOptions {
	return PruneOptions{OlderThanDays: s.OlderThanDays, KeepLabels: s.KeepLabels, DanglingOnly: s.DanglingOnly}
}

// ScheduleStore persists cleanup schedules, one per environment.
type ScheduleStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewScheduleStore returns a store over database.
func NewScheduleStore(database *sql.DB) *ScheduleStore {
	return &ScheduleStore{db: database, now: func() time.Time { return time.Now().UTC() }}
}

const scheduleColumns = `id, environment_id, enabled, cron, older_than_days, keep_labels, dangling_only,
	last_run_at, last_result, next_run_at, created_at, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanSchedule(row rowScanner) (*CleanupSchedule, error) {
	var (
		s                  CleanupSchedule
		enabled, dangling  int
		labels, lastResult string
	)
	if err := row.Scan(&s.ID, &s.EnvironmentID, &enabled, &s.Cron, &s.OlderThanDays, &labels, &dangling,
		&s.LastRunAt, &lastResult, &s.NextRunAt, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	s.Enabled, s.DanglingOnly = enabled != 0, dangling != 0
	s.KeepLabels = []string{}
	if labels != "" {
		if err := json.Unmarshal([]byte(labels), &s.KeepLabels); err != nil {
			return nil, fmt.Errorf("decoding keep labels: %w", err)
		}
	}
	if lastResult != "" {
		var r CleanupResult
		if err := json.Unmarshal([]byte(lastResult), &r); err != nil {
			return nil, fmt.Errorf("decoding last result: %w", err)
		}
		s.LastResult = &r
	}
	return &s, nil
}

// Get returns the environment's schedule, or nil when it has none.
func (st *ScheduleStore) Get(ctx context.Context, envID string) (*CleanupSchedule, error) {
	s, err := scanSchedule(st.db.QueryRowContext(ctx,
		`SELECT `+scheduleColumns+` FROM image_cleanup_schedules WHERE environment_id = ?`, envID)) // SQL identifier: constant column list
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the cleanup schedule: %w", err)
	}
	return s, nil
}

// normalize validates in and applies the defaults, returning the cleaned input.
func (in ScheduleInput) normalize() (ScheduleInput, error) {
	in.Cron = strings.TrimSpace(in.Cron)
	if !cronspec.Valid(in.Cron) {
		return in, ErrInvalidCron
	}
	if in.OlderThanDays == 0 {
		in.OlderThanDays = defaultOlderThanDays
	}
	seen := map[string]bool{}
	labels := make([]string, 0, len(in.KeepLabels))
	for _, l := range in.KeepLabels {
		l = strings.TrimSpace(l)
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		labels = append(labels, l)
	}
	in.KeepLabels = labels
	if err := (PruneOptions{OlderThanDays: in.OlderThanDays, KeepLabels: labels}).Validate(); err != nil {
		return in, err
	}
	return in, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nextRun is the first time spec fires after from, or "" when the schedule is off.
func nextRun(enabled bool, spec string, from time.Time) string {
	if !enabled {
		return ""
	}
	// No match inside the lookahead leaves the schedule with no next run, never due, rather
	// than cronspec.Next's fallback of one minute from now.
	next, ok := nextWithin(spec, from, scheduleLookaheadYears)
	if !ok {
		return ""
	}
	return next.UTC().Format(time.RFC3339)
}

// Save creates or updates the environment's schedule.
func (st *ScheduleStore) Save(ctx context.Context, envID string, in ScheduleInput) (*CleanupSchedule, error) {
	in, err := in.normalize()
	if err != nil {
		return nil, err
	}
	if in.Enabled {
		if _, ok := nextWithin(in.Cron, st.now(), scheduleLookaheadYears); !ok {
			return nil, ErrNeverRuns
		}
	}
	if in.Enabled && shortestGap(in.Cron, st.now()) < minScheduleInterval {
		return nil, ErrIntervalTooShort
	}
	labels, err := json.Marshal(in.KeepLabels)
	if err != nil {
		return nil, fmt.Errorf("encoding keep labels: %w", err)
	}
	now := st.now().UTC()
	stamp := now.Format(time.RFC3339)
	next := nextRun(in.Enabled, in.Cron, now)

	// Only a row of the environments table has a Docker daemon to clean; a Kubernetes cluster is
	// owned by its plugin and has no such row, so it is refused here as an unknown environment.
	var envKnown int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM environments WHERE id = ?`, envID).Scan(&envKnown); err != nil {
		return nil, fmt.Errorf("checking the environment: %w", err)
	}
	if envKnown == 0 {
		return nil, ErrUnknownEnvironment
	}
	existing, err := st.Get(ctx, envID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		_, err = st.db.ExecContext(ctx,
			`INSERT INTO image_cleanup_schedules (id, environment_id, enabled, cron, older_than_days, keep_labels, dangling_only,
			 next_run_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), envID, boolInt(in.Enabled), in.Cron, in.OlderThanDays, string(labels), boolInt(in.DanglingOnly), next, stamp, stamp)
	} else {
		_, err = st.db.ExecContext(ctx,
			`UPDATE image_cleanup_schedules SET enabled = ?, cron = ?, older_than_days = ?, keep_labels = ?, dangling_only = ?,
			 next_run_at = ?, updated_at = ? WHERE environment_id = ?`,
			boolInt(in.Enabled), in.Cron, in.OlderThanDays, string(labels), boolInt(in.DanglingOnly), next, stamp, envID)
	}
	if err != nil {
		return nil, fmt.Errorf("saving the cleanup schedule: %w", err)
	}
	return st.Get(ctx, envID)
}

// Delete removes the environment's schedule and reports whether there was one.
func (st *ScheduleStore) Delete(ctx context.Context, envID string) (bool, error) {
	res, err := st.db.ExecContext(ctx, `DELETE FROM image_cleanup_schedules WHERE environment_id = ?`, envID)
	if err != nil {
		return false, fmt.Errorf("deleting the cleanup schedule: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// due lists the enabled schedules whose next run is at or before now.
func (st *ScheduleStore) due(ctx context.Context, now time.Time) ([]CleanupSchedule, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+scheduleColumns+` FROM image_cleanup_schedules
		 WHERE enabled = 1 AND next_run_at != '' AND next_run_at <= ? ORDER BY next_run_at LIMIT 1000`, // SQL identifier: constant column list
		now.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("listing due cleanup schedules: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	var out []CleanupSchedule
	for rows.Next() { // bounded by the LIMIT in the query
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a due cleanup schedule: %w", err)
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

// claim moves a schedule's next run past the one it was due for; it reports false when
// another node or tick already claimed that run, so a due run fires once.
func (st *ScheduleStore) claim(ctx context.Context, s CleanupSchedule, now time.Time) (bool, error) {
	res, err := st.db.ExecContext(ctx,
		`UPDATE image_cleanup_schedules SET next_run_at = ? WHERE id = ? AND next_run_at = ? AND enabled = 1`,
		nextRun(true, s.Cron, now), s.ID, s.NextRunAt)
	if err != nil {
		return false, fmt.Errorf("claiming the cleanup run: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// record stores the outcome of a run.
func (st *ScheduleStore) record(ctx context.Context, id string, ranAt time.Time, r CleanupResult) error {
	payload, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("encoding the cleanup result: %w", err)
	}
	if _, err := st.db.ExecContext(ctx,
		`UPDATE image_cleanup_schedules SET last_run_at = ?, last_result = ?, updated_at = ? WHERE id = ?`,
		ranAt.UTC().Format(time.RFC3339), string(payload), st.now().UTC().Format(time.RFC3339), id); err != nil {
		return fmt.Errorf("recording the cleanup result: %w", err)
	}
	return nil
}
