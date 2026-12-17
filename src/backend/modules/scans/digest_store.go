// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// Validation errors a digest save can return; the handler maps each onto an i18n code.
var (
	// ErrDigestName is returned for an empty or over-long name.
	ErrDigestName = errors.New("scan digest name is required and at most 120 characters")
	// ErrDigestCron is returned when the schedule is not a five-field cron expression.
	ErrDigestCron = errors.New("invalid scan digest cron")
	// ErrDigestInterval is returned when the schedule fires more often than minDigestInterval.
	ErrDigestInterval = errors.New("the scan digest runs more often than every 15 minutes")
	// ErrDigestSeverity is returned for a severity floor that is not critical, high, medium or low.
	ErrDigestSeverity = errors.New("invalid scan digest severity floor")
	// ErrDigestNoChannel is returned when no notification channel is chosen.
	ErrDigestNoChannel = errors.New("a scan digest needs at least one channel")
	// ErrDigestUnknownChannel is returned when a chosen channel does not exist.
	ErrDigestUnknownChannel = errors.New("unknown channel for the scan digest")
	// ErrDigestUnknownEnv is returned when a chosen environment does not exist.
	ErrDigestUnknownEnv = errors.New("unknown environment for the scan digest")
	// ErrDigestNoContent is returned when every content switch is off.
	ErrDigestNoContent = errors.New("a scan digest needs at least one content section")
	// ErrDigestTopN is returned when the top-N size is out of range.
	ErrDigestTopN = errors.New("scan digest top N must be between 1 and 100")
	// ErrDigestMissing is returned when the digest to change or delete does not exist.
	ErrDigestMissing = errors.New("scan digest not found")
)

const (
	// minDigestInterval is the shortest gap a digest may have between two runs; every run reads
	// the latest scan of each image, so a tighter loop only adds load.
	minDigestInterval = 15 * time.Minute
	// digestProbeWindow is how far ahead of the save shortestDigestGap looks for two runs too close together.
	digestProbeWindow = 7 * 24 * time.Hour
	// defaultDigestTopN is the top-images size used when none is given.
	defaultDigestTopN = 10
	// maxDigestTopN caps the top-images list so a message stays readable.
	maxDigestTopN = 100
	// maxDigestName bounds a digest name in characters.
	maxDigestName = 120
	// maxDigests bounds the list read.
	maxDigests = 1000
)

// digestSeverities are the accepted severity floors, worst first.
var digestSeverities = []string{"critical", "high", "medium", "low"}

// shortestDigestGap is the smallest gap between consecutive run times of spec over the
// digestProbeWindow after from. A schedule that never fires reports 0, so it fails the interval check.
func shortestDigestGap(spec string, from time.Time) time.Duration {
	prev := cronspec.Next(spec, from)
	if !cronspec.Matches(spec, prev) {
		return 0
	}
	shortest := time.Duration(1<<63 - 1)
	for end := from.Add(digestProbeWindow); prev.Before(end); {
		next := cronspec.Next(spec, prev)
		if !cronspec.Matches(spec, next) {
			break // nothing later in the window; a never-matching tail is not a short gap
		}
		if gap := next.Sub(prev); gap < shortest {
			shortest = gap
		}
		prev = next
	}
	return shortest
}

// DigestInput is what an operator sets on a scan digest.
type DigestInput struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Environments limits the digest; empty means every environment.
	Environments []string `json:"environments"`
	// Channels are the communication channel ids the digest is sent to.
	Channels []string `json:"channels"`
	// SeverityFloor is the lowest severity that counts: critical, high, medium or low.
	SeverityFloor    string `json:"severityFloor"`
	IncludeNew       bool   `json:"includeNew"`
	FixableOnly      bool   `json:"fixableOnly"`
	IncludeTotals    bool   `json:"includeTotals"`
	IncludeTopImages bool   `json:"includeTopImages"`
	TopN             int    `json:"topN"`
	SendWhenEmpty    bool   `json:"sendWhenEmpty"`
	Cron             string `json:"cron"`
}

// DigestResult is what the last run of a digest did.
type DigestResult struct {
	// Sent counts the channels the digest reached.
	Sent int `json:"sent"`
	// Vulnerabilities is how many findings the digest covered.
	Vulnerabilities int `json:"vulnerabilities"`
	// New is how many findings were new since the previous digest.
	New int `json:"new"`
	// Failed holds one redacted message per channel that could not be reached.
	Failed []string `json:"failed,omitempty"`
	// Error is set when the run failed as a whole.
	Error string `json:"error,omitempty"`
	// Skipped names why a due run sent nothing: "empty" when there was nothing to report.
	Skipped string `json:"skipped,omitempty"`
	// At is when this attempt ran, whether or not it reached a channel; last_run_at moves only on success.
	At string `json:"at,omitempty"`
}

// skippedEmpty is DigestResult.Skipped for a run with nothing to report.
const skippedEmpty = "empty"

// Digest is one stored scan digest.
type Digest struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Enabled          bool          `json:"enabled"`
	Environments     []string      `json:"environments"`
	Channels         []string      `json:"channels"`
	SeverityFloor    string        `json:"severityFloor"`
	IncludeNew       bool          `json:"includeNew"`
	FixableOnly      bool          `json:"fixableOnly"`
	IncludeTotals    bool          `json:"includeTotals"`
	IncludeTopImages bool          `json:"includeTopImages"`
	TopN             int           `json:"topN"`
	SendWhenEmpty    bool          `json:"sendWhenEmpty"`
	Cron             string        `json:"cron"`
	LastRunAt        string        `json:"lastRunAt"`
	LastResult       *DigestResult `json:"lastResult"`
	NextRunAt        string        `json:"nextRunAt"`
	CreatedAt        string        `json:"createdAt"`
	UpdatedAt        string        `json:"updatedAt"`
}

// DigestStore persists scan digests.
type DigestStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewDigestStore returns a store over database.
func NewDigestStore(database *sql.DB) *DigestStore {
	return &DigestStore{db: database, now: func() time.Time { return time.Now().UTC() }}
}

const digestColumns = `id, name, enabled, environments, channels, severity_floor, include_new, fixable_only, include_totals,
	include_top_images, top_n, send_when_empty, cron, last_run_at, last_result, next_run_at, created_at, updated_at`

type digestRow interface{ Scan(dest ...any) error }

func scanDigest(row digestRow) (*Digest, error) {
	var (
		d                                            Digest
		enabled, incNew, fixable, totals, top, empty int
		envs, channels, lastResult                   string
	)
	if err := row.Scan(&d.ID, &d.Name, &enabled, &envs, &channels, &d.SeverityFloor, &incNew, &fixable, &totals,
		&top, &d.TopN, &empty, &d.Cron, &d.LastRunAt, &lastResult, &d.NextRunAt, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	d.Enabled, d.IncludeNew, d.FixableOnly = enabled != 0, incNew != 0, fixable != 0
	d.IncludeTotals, d.IncludeTopImages, d.SendWhenEmpty = totals != 0, top != 0, empty != 0
	d.Environments, d.Channels = []string{}, []string{}
	if err := json.Unmarshal([]byte(envs), &d.Environments); err != nil {
		return nil, fmt.Errorf("decoding digest environments: %w", err)
	}
	if err := json.Unmarshal([]byte(channels), &d.Channels); err != nil {
		return nil, fmt.Errorf("decoding digest channels: %w", err)
	}
	if lastResult != "" {
		var r DigestResult
		if err := json.Unmarshal([]byte(lastResult), &r); err != nil {
			return nil, fmt.Errorf("decoding digest last result: %w", err)
		}
		d.LastResult = &r
	}
	return &d, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// digestNextRun is the first time spec fires after from, or "" when the digest is off.
func digestNextRun(enabled bool, spec string, from time.Time) string {
	if !enabled {
		return ""
	}
	return cronspec.Next(spec, from).UTC().Format(time.RFC3339)
}

// cleanList trims, drops blanks and removes duplicates, keeping the first occurrence.
func cleanList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// normalize validates in and applies defaults, returning the cleaned input.
func (in DigestInput) normalize(now time.Time) (DigestInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxDigestName {
		return in, ErrDigestName
	}
	in.Cron = strings.TrimSpace(in.Cron)
	// A valid expression that selects no minute within a year, such as 31 February, would never run.
	if !cronspec.Valid(in.Cron) || !cronspec.Matches(in.Cron, cronspec.Next(in.Cron, now)) {
		return in, ErrDigestCron
	}
	if shortestDigestGap(in.Cron, now) < minDigestInterval {
		return in, ErrDigestInterval
	}
	in.SeverityFloor = strings.ToLower(strings.TrimSpace(in.SeverityFloor))
	if in.SeverityFloor == "" {
		in.SeverityFloor = "high"
	}
	valid := false
	for _, s := range digestSeverities {
		valid = valid || s == in.SeverityFloor
	}
	if !valid {
		return in, ErrDigestSeverity
	}
	in.Channels = cleanList(in.Channels)
	if len(in.Channels) == 0 {
		return in, ErrDigestNoChannel
	}
	in.Environments = cleanList(in.Environments)
	if !in.IncludeNew && !in.IncludeTotals && !in.IncludeTopImages {
		return in, ErrDigestNoContent
	}
	if in.TopN == 0 {
		in.TopN = defaultDigestTopN
	}
	if in.TopN < 1 || in.TopN > maxDigestTopN {
		return in, ErrDigestTopN
	}
	return in, nil
}

// checkRefs confirms every chosen channel and environment exists.
func (st *DigestStore) checkRefs(ctx context.Context, in DigestInput) error {
	for _, id := range in.Channels {
		var n int
		if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM communication_channels WHERE id = ?`, id).Scan(&n); err != nil {
			return fmt.Errorf("checking the channel: %w", err)
		}
		if n == 0 {
			return ErrDigestUnknownChannel
		}
	}
	for _, id := range in.Environments {
		var n int
		if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM environments WHERE id = ?`, id).Scan(&n); err != nil {
			return fmt.Errorf("checking the environment: %w", err)
		}
		if n == 0 {
			return ErrDigestUnknownEnv
		}
	}
	return nil
}

// List returns every digest, oldest first.
func (st *DigestStore) List(ctx context.Context) ([]Digest, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+digestColumns+` FROM scan_digests ORDER BY created_at, id LIMIT ?`, maxDigests) // SQL identifier: constant column list
	if err != nil {
		return nil, fmt.Errorf("listing scan digests: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	out := []Digest{}
	for rows.Next() { // bounded by the LIMIT in the query
		d, err := scanDigest(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a scan digest: %w", err)
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// DigestChannel is what the digest form may know of a communication channel: enough to pick it, nothing of its config.
type DigestChannel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Channels lists the enabled communication channels a digest can be sent to.
func (st *DigestStore) Channels(ctx context.Context) ([]DigestChannel, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT id, name, channel_type FROM communication_channels WHERE enabled = 1 ORDER BY name, id LIMIT ?`, maxDigests)
	if err != nil {
		return nil, fmt.Errorf("listing digest channels: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	out := []DigestChannel{}
	for rows.Next() { // bounded by the LIMIT in the query
		var c DigestChannel
		if err := rows.Scan(&c.ID, &c.Name, &c.Type); err != nil {
			return nil, fmt.Errorf("reading a digest channel: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Get returns one digest, or nil when it does not exist.
func (st *DigestStore) Get(ctx context.Context, id string) (*Digest, error) {
	d, err := scanDigest(st.db.QueryRowContext(ctx, `SELECT `+digestColumns+` FROM scan_digests WHERE id = ?`, id)) // SQL identifier: constant column list
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the scan digest: %w", err)
	}
	return d, nil
}

// Create validates and stores a new digest.
func (st *DigestStore) Create(ctx context.Context, in DigestInput) (*Digest, error) {
	return st.save(ctx, "", in)
}

// Update validates and replaces the digest id; it returns ErrDigestMissing when there is none.
func (st *DigestStore) Update(ctx context.Context, id string, in DigestInput) (*Digest, error) {
	return st.save(ctx, id, in)
}

func (st *DigestStore) save(ctx context.Context, id string, in DigestInput) (*Digest, error) {
	now := st.now().UTC()
	in, err := in.normalize(now)
	if err != nil {
		return nil, err
	}
	if err := st.checkRefs(ctx, in); err != nil {
		return nil, err
	}
	envs, err := json.Marshal(in.Environments)
	if err != nil {
		return nil, fmt.Errorf("encoding digest environments: %w", err)
	}
	channels, err := json.Marshal(in.Channels)
	if err != nil {
		return nil, fmt.Errorf("encoding digest channels: %w", err)
	}
	stamp := now.Format(time.RFC3339)
	next := digestNextRun(in.Enabled, in.Cron, now)
	if id == "" {
		id = xid.New().String()
		_, err = st.db.ExecContext(ctx,
			`INSERT INTO scan_digests (id, name, enabled, environments, channels, severity_floor, include_new, fixable_only,
			 include_totals, include_top_images, top_n, send_when_empty, cron, next_run_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.Name, b2i(in.Enabled), string(envs), string(channels), in.SeverityFloor, b2i(in.IncludeNew), b2i(in.FixableOnly),
			b2i(in.IncludeTotals), b2i(in.IncludeTopImages), in.TopN, b2i(in.SendWhenEmpty), in.Cron, next, stamp, stamp)
	} else {
		var res sql.Result
		res, err = st.db.ExecContext(ctx,
			`UPDATE scan_digests SET name = ?, enabled = ?, environments = ?, channels = ?, severity_floor = ?, include_new = ?,
			 fixable_only = ?, include_totals = ?, include_top_images = ?, top_n = ?, send_when_empty = ?, cron = ?, next_run_at = ?,
			 updated_at = ? WHERE id = ?`,
			in.Name, b2i(in.Enabled), string(envs), string(channels), in.SeverityFloor, b2i(in.IncludeNew), b2i(in.FixableOnly),
			b2i(in.IncludeTotals), b2i(in.IncludeTopImages), in.TopN, b2i(in.SendWhenEmpty), in.Cron, next, stamp, id)
		if err == nil && db.RowsAffected(res) == 0 {
			return nil, ErrDigestMissing
		}
	}
	if err != nil {
		return nil, fmt.Errorf("saving the scan digest: %w", err)
	}
	return st.Get(ctx, id)
}

// Delete removes a digest and reports whether there was one.
func (st *DigestStore) Delete(ctx context.Context, id string) (bool, error) {
	res, err := st.db.ExecContext(ctx, `DELETE FROM scan_digests WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("deleting the scan digest: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// due lists the enabled digests whose next run is at or before now.
func (st *DigestStore) due(ctx context.Context, now time.Time) ([]Digest, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+digestColumns+` FROM scan_digests
		 WHERE enabled = 1 AND next_run_at != '' AND next_run_at <= ? ORDER BY next_run_at LIMIT ?`, // SQL identifier: constant column list
		now.UTC().Format(time.RFC3339), maxDigests)
	if err != nil {
		return nil, fmt.Errorf("listing due scan digests: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	var out []Digest
	for rows.Next() { // bounded by the LIMIT in the query
		d, err := scanDigest(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a due scan digest: %w", err)
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// claim moves a digest's next run past the one it was due for; it reports false when another
// node or tick already claimed that run, so a due run fires once.
func (st *DigestStore) claim(ctx context.Context, d Digest, now time.Time) (bool, error) {
	res, err := st.db.ExecContext(ctx,
		`UPDATE scan_digests SET next_run_at = ? WHERE id = ? AND next_run_at = ? AND enabled = 1`,
		digestNextRun(true, d.Cron, now), d.ID, d.NextRunAt)
	if err != nil {
		return false, fmt.Errorf("claiming the scan digest run: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// advancesWindow reports whether a run moves the "new since the last digest" window forward: only
// when a channel received the digest, or there was nothing to report. A run that reached nobody
// keeps the previous window, so the findings it would have carried go out with the next run.
func (r DigestResult) advancesWindow() bool {
	return r.Error == "" && (r.Sent > 0 || r.Skipped != "")
}

// record stores the outcome of a run. last_run_at, the start of the next digest's window, moves only
// when the run advancesWindow; last_result always records the attempt, with its time.
func (st *DigestStore) record(ctx context.Context, id string, ranAt time.Time, r DigestResult) error {
	stamp := ranAt.UTC().Format(time.RFC3339)
	r.At = stamp
	payload, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("encoding the scan digest result: %w", err)
	}
	query := `UPDATE scan_digests SET last_result = ? WHERE id = ?`
	args := []any{string(payload), id}
	if r.advancesWindow() {
		query = `UPDATE scan_digests SET last_result = ?, last_run_at = ? WHERE id = ?`
		args = []any{string(payload), stamp, id}
	}
	if _, err := st.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("recording the scan digest result: %w", err)
	}
	return nil
}
