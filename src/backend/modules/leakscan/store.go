// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Finding classes: a literal leak, a value McHarbor delivered on purpose, or an older version.
const (
	ClassLeak      = "leak"
	ClassDelivered = "delivered"
	ClassOldValue  = "old_value"
)

// Finding statuses.
const (
	StatusOpen         = "open"
	StatusAcknowledged = "acknowledged"
	StatusResolved     = "resolved"
)

// Run statuses.
const (
	RunQueued  = "queued"
	RunRunning = "running"
	RunDone    = "done"
	RunFailed  = "failed"
)

// DefaultCron is the schedule a fresh install runs on: every six hours.
const DefaultCron = "0 */6 * * *"

// ErrFindingNotFound is a finding id that does not exist.
var ErrFindingNotFound = errors.New("leak finding not found")

// Location says where a hit is, never what is around it.
type Location struct {
	Field     string `json:"field,omitempty"`
	Path      string `json:"path,omitempty"`
	Line      int    `json:"line,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
	Offset    int    `json:"offset"`
}

// Finding is one place a vault value was seen. It has no text field: no snippet is ever stored.
type Finding struct {
	ID       string `json:"id"`
	SecretID string `json:"secretId"`
	// SourceID and ExternalRef are set, and SecretID empty, for an external source's copy.
	SourceID      string   `json:"sourceId,omitempty"`
	ExternalRef   string   `json:"externalRef,omitempty"`
	SecretName    string   `json:"secretName"`
	SecretVersion int      `json:"secretVersion"`
	Variant       string   `json:"variant"`
	Kind          string   `json:"kind"`
	EnvironmentID string   `json:"environmentId"`
	ResourceType  string   `json:"resourceType"`
	ResourceID    string   `json:"resourceId"`
	ResourceName  string   `json:"resourceName"`
	Location      Location `json:"location"`
	Class         string   `json:"class"`
	Status        string   `json:"status"`
	History       bool     `json:"history"`
	FirstSeen     string   `json:"firstSeen"`
	LastSeen      string   `json:"lastSeen"`
	AckBy         string   `json:"ackBy,omitempty"`
	AckReason     string   `json:"ackReason,omitempty"`
	AckAt         string   `json:"ackAt,omitempty"`
}

// Run is one scan: when, how much it read, what it found and what it could not finish.
type Run struct {
	ID           string   `json:"id"`
	Trigger      string   `json:"trigger"`
	StartedBy    string   `json:"startedBy,omitempty"`
	StartedAt    string   `json:"startedAt"`
	FinishedAt   string   `json:"finishedAt,omitempty"`
	Status       string   `json:"status"`
	BytesScanned int64    `json:"bytesScanned"`
	FindingsNew  int      `json:"findingsNew"`
	Partial      bool     `json:"partial"`
	Remainder    []string `json:"remainder"`
	// Failed names the source kinds that returned an error; the error itself is in the log.
	Failed []string `json:"failed"`
}

// SourceSetting is one row of the sources table: a kind, optionally narrowed to one environment.
type SourceSetting struct {
	Kind          string `json:"kind"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Enabled       bool   `json:"enabled"`
	MaxBytes      int64  `json:"maxBytes"`
}

// Store owns every read and write of the leak scan tables.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore builds the store over the application database.
func NewStore(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

func (s *Store) stamp() string { return s.now().UTC().Format(time.RFC3339) }

func closeRows(rows *sql.Rows) { closeutil.Report(rows.Close(), "rows") }

// staleRun is how long a running run may go without a heartbeat before it counts as abandoned (its
// node stopped): another node may then claim the next run, and the stale row is closed as failed.
const staleRun = 10 * time.Minute

// QueueRun records a requested run as queued, for the leader to claim. A run already waiting is
// reused, so pressing Run now twice queues one run, not two.
func (s *Store) QueueRun(ctx context.Context, trigger, userID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM leak_scan_runs WHERE status = ? ORDER BY created_at LIMIT 1", RunQueued).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("reading the queued leak scan: %w", err)
	}
	id = xid.New().String()
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO leak_scan_runs (id, trigger_kind, started_by, started_at, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, trigger, userID, now, RunQueued, now, now); err != nil {
		return "", fmt.Errorf("queueing the leak scan: %w", err)
	}
	return id, nil
}

// NextQueued is the oldest queued run, if any.
func (s *Store) NextQueued(ctx context.Context) (string, bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM leak_scan_runs WHERE status = ? ORDER BY created_at LIMIT 1", RunQueued).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading the queued leak scan: %w", err)
	}
	return id, true, nil
}

// claimRunSQL is the claim. The live-run guard reads the table through a derived table: MySQL
// refuses an UPDATE whose subquery names the same table directly (error 1093), while a derived
// table is materialised first; SQLite, Postgres and SQL Server accept both forms.
const claimRunSQL = `UPDATE leak_scan_runs SET status = ?, claimed_by = ?, started_at = ?, updated_at = ?
	WHERE id = ? AND status = ?
	  AND NOT EXISTS (SELECT 1 FROM (SELECT id FROM leak_scan_runs WHERE status = ? AND updated_at > ?) AS live)`

// ClaimRun moves a queued run to running for node, in one conditional statement: it fails when any
// other run is running and alive, so two nodes (or two requests) can never run at once.
func (s *Store) ClaimRun(ctx context.Context, id, node string) (bool, error) {
	now := s.now().UTC()
	res, err := s.db.ExecContext(ctx, claimRunSQL,
		RunRunning, node, now.Format(time.RFC3339), now.Format(time.RFC3339), id, RunQueued,
		RunRunning, now.Add(-staleRun).Format(time.RFC3339))
	if err != nil {
		return false, fmt.Errorf("claiming the leak scan: %w", err)
	}
	return coredb.RowsAffected(res) == 1, nil
}

// Heartbeat marks a running run alive.
func (s *Store) Heartbeat(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE leak_scan_runs SET updated_at = ? WHERE id = ? AND status = ?", s.stamp(), id, RunRunning); err != nil {
		return fmt.Errorf("recording the leak scan heartbeat: %w", err)
	}
	return nil
}

// FinishRun records a run's outcome.
func (s *Store) FinishRun(ctx context.Context, r Run) error {
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `UPDATE leak_scan_runs SET finished_at = ?, status = ?, bytes_scanned = ?,
		findings_new = ?, partial = ?, remainder = ?, error = ?, updated_at = ? WHERE id = ?`,
		now, r.Status, r.BytesScanned, r.FindingsNew, boolInt(r.Partial), strings.Join(r.Remainder, ","),
		strings.Join(r.Failed, ","), now, r.ID); err != nil {
		return fmt.Errorf("finishing the leak scan run: %w", err)
	}
	return nil
}

// AbandonRunning closes, as failed, running rows whose node stopped sending heartbeats, so the
// history is honest. A live run on another node is left alone.
func (s *Store) AbandonRunning(ctx context.Context) error {
	now := s.now().UTC()
	if _, err := s.db.ExecContext(ctx, `UPDATE leak_scan_runs SET status = ?, finished_at = ?, updated_at = ? WHERE status = ? AND updated_at <= ?`,
		RunFailed, now.Format(time.RFC3339), now.Format(time.RFC3339), RunRunning, now.Add(-staleRun).Format(time.RFC3339)); err != nil {
		return fmt.Errorf("closing abandoned leak scan runs: %w", err)
	}
	return nil
}

// Runs lists the most recent runs, newest first.
func (s *Store) Runs(ctx context.Context, limit int) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, trigger_kind, started_by, started_at, COALESCE(finished_at, ''), status,
		bytes_scanned, findings_new, partial, remainder, error FROM leak_scan_runs ORDER BY started_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listing leak scan runs: %w", err)
	}
	defer closeRows(rows)
	out := []Run{}
	for rows.Next() {
		var r Run
		var partial int
		var remainder, failed string
		if err := rows.Scan(&r.ID, &r.Trigger, &r.StartedBy, &r.StartedAt, &r.FinishedAt, &r.Status,
			&r.BytesScanned, &r.FindingsNew, &partial, &remainder, &failed); err != nil {
			return nil, fmt.Errorf("scanning a leak scan run: %w", err)
		}
		r.Partial = partial == 1
		r.Remainder = splitList(remainder)
		r.Failed = splitList(failed)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating leak scan runs: %w", err)
	}
	return out, nil
}

func splitList(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Sources lists the source settings rows.
func (s *Store) Sources(ctx context.Context) ([]SourceSetting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, COALESCE(environment_id, ''), enabled, max_bytes FROM leak_scan_sources
		ORDER BY kind, COALESCE(environment_id, '') LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing leak scan sources: %w", err)
	}
	defer closeRows(rows)
	out := []SourceSetting{}
	for rows.Next() {
		var r SourceSetting
		var enabled int
		if err := rows.Scan(&r.Kind, &r.EnvironmentID, &enabled, &r.MaxBytes); err != nil {
			return nil, fmt.Errorf("scanning a leak scan source: %w", err)
		}
		r.Enabled = enabled == 1
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating leak scan sources: %w", err)
	}
	return out, nil
}

// ReplaceSources swaps the whole sources table for rows, in one transaction.
func (s *Store) ReplaceSources(ctx context.Context, rows []SourceSetting) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning the sources update: %w", err)
	}
	defer coredb.RollbackTx(tx)
	if _, err := tx.ExecContext(ctx, "DELETE FROM leak_scan_sources"); err != nil {
		return fmt.Errorf("clearing leak scan sources: %w", err)
	}
	now := s.stamp()
	for _, r := range rows {
		var env any
		if r.EnvironmentID != "" {
			env = r.EnvironmentID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO leak_scan_sources (id, kind, environment_id, enabled, max_bytes, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, xid.New().String(), r.Kind, env, boolInt(r.Enabled), r.MaxBytes, now, now); err != nil {
			return fmt.Errorf("storing a leak scan source: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing leak scan sources: %w", err)
	}
	return nil
}

// Cron is the stored schedule, DefaultCron when none was set.
func (s *Store) Cron(ctx context.Context) (string, error) {
	var cron string
	err := s.db.QueryRowContext(ctx, "SELECT cron FROM leak_scan_settings WHERE id = 'default'").Scan(&cron)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultCron, nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the leak scan schedule: %w", err)
	}
	return cron, nil
}

// SetCron stores the schedule.
func (s *Store) SetCron(ctx context.Context, cron string) error {
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO leak_scan_settings (id, cron, created_at, updated_at) VALUES ('default', ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET cron = excluded.cron, updated_at = excluded.updated_at`, cron, now, now); err != nil {
		return fmt.Errorf("storing the leak scan schedule: %w", err)
	}
	return nil
}

// Cursor reads a source's position for one resource, "" when there is none.
func (s *Store) Cursor(ctx context.Context, kind, key string) string {
	var c string
	if err := s.db.QueryRowContext(ctx, "SELECT resume_token FROM leak_scan_positions WHERE kind = ? AND resource_key = ?", kind, key).Scan(&c); err != nil {
		return ""
	}
	return c
}

// SetCursor records a source's position for one resource.
func (s *Store) SetCursor(ctx context.Context, kind, key, cursor string) error {
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO leak_scan_positions (id, kind, resource_key, resume_token, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (kind, resource_key) DO UPDATE SET resume_token = excluded.resume_token, updated_at = excluded.updated_at`,
		xid.New().String(), kind, key, cursor, now, now); err != nil {
		return fmt.Errorf("storing a leak scan cursor: %w", err)
	}
	return nil
}

// UpsertFinding records a sighting: a new finding is inserted open, a known one gets its last-seen
// time, location and class refreshed, and a resolved one reopens. It reports whether it was new
// (or reopened).
func (s *Store) UpsertFinding(ctx context.Context, dedupe string, f Finding) (bool, error) {
	loc, err := json.Marshal(f.Location)
	if err != nil {
		return false, fmt.Errorf("encoding a finding location: %w", err)
	}
	now := s.stamp()
	var id, status string
	err = s.db.QueryRowContext(ctx, "SELECT id, status FROM leak_findings WHERE dedupe_key = ?", dedupe).Scan(&id, &status)
	if errors.Is(err, sql.ErrNoRows) {
		var secretID any
		if f.SecretID != "" {
			secretID = f.SecretID
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO leak_findings (id, dedupe_key, secret_id, source_id, external_ref, secret_version, variant, kind,
			environment_id, resource_type, resource_id, resource_name, location, class, status, history, first_seen, last_seen,
			created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), dedupe, secretID, f.SourceID, f.ExternalRef, f.SecretVersion, f.Variant, f.Kind, f.EnvironmentID, f.ResourceType,
			f.ResourceID, f.ResourceName, string(loc), f.Class, StatusOpen, boolInt(f.History), now, now, now, now); err != nil {
			return false, fmt.Errorf("storing a leak finding: %w", err)
		}
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading a leak finding: %w", err)
	}
	next := status
	if status == StatusResolved {
		next = StatusOpen
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE leak_findings SET last_seen = ?, location = ?, class = ?, resource_name = ?,
		status = ?, updated_at = ? WHERE id = ?`, now, string(loc), f.Class, f.ResourceName, next, now, id); err != nil {
		return false, fmt.Errorf("updating a leak finding: %w", err)
	}
	return status == StatusResolved, nil
}

// ResolveUnseen resolves the open and acknowledged non-history findings of kinds that a run read in
// full and did not see again: the literal was removed, so the finding closes on its own.
// Only findings in an environment the kind read are touched (read reports it): a source switched
// off for an environment did not see its literals go away, so those findings stay as they were.
func (s *Store) ResolveUnseen(ctx context.Context, kinds []string, read func(kind, envID string) bool, runStart string) (int, error) {
	total := 0
	// bounded by the six source kinds.
	for _, kind := range kinds {
		ids, err := s.unseen(ctx, kind, read, runStart)
		if err != nil {
			return total, err
		}
		// bounded by the 1000 findings unseen() reads.
		for _, id := range ids {
			res, err := s.db.ExecContext(ctx, "UPDATE leak_findings SET status = ?, updated_at = ? WHERE id = ?", StatusResolved, s.stamp(), id)
			if err != nil {
				return total, fmt.Errorf("resolving an unseen leak finding: %w", err)
			}
			total += int(coredb.RowsAffected(res))
		}
	}
	return total, nil
}

// CopyFinding is an unresolved finding on an external source's copy.
type CopyFinding struct {
	ID, SourceID, Ref string
	// Acknowledged marks a finding a person accepted; its reason is kept when it resolves.
	Acknowledged bool
}

// UnresolvedCopyFindings lists the open and acknowledged findings on external copies.
func (s *Store) UnresolvedCopyFindings(ctx context.Context) ([]CopyFinding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, source_id, external_ref, status FROM leak_findings
		WHERE source_id <> '' AND status <> ? ORDER BY id LIMIT 1000`, StatusResolved)
	if err != nil {
		return nil, fmt.Errorf("listing copy findings: %w", err)
	}
	defer closeRows(rows)
	var out []CopyFinding
	for rows.Next() {
		var f CopyFinding
		var status string
		if err := rows.Scan(&f.ID, &f.SourceID, &f.Ref, &status); err != nil {
			return nil, fmt.Errorf("scanning a copy finding: %w", err)
		}
		f.Acknowledged = status == StatusAcknowledged
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating copy findings: %w", err)
	}
	return out, nil
}

// ResolveAcknowledged marks an acknowledged finding resolved and appends note to its reason, so the
// acknowledgement (who, when, why) stays on the record.
func (s *Store) ResolveAcknowledged(ctx context.Context, id, note string) error {
	var reason string
	if err := s.db.QueryRowContext(ctx, "SELECT ack_reason FROM leak_findings WHERE id = ?", id).Scan(&reason); err != nil {
		return fmt.Errorf("reading a leak finding's reason: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE leak_findings SET status = ?, ack_reason = ?, updated_at = ? WHERE id = ?", StatusResolved, reason+" ("+note+")", s.stamp(), id); err != nil {
		return fmt.Errorf("resolving an acknowledged leak finding: %w", err)
	}
	return nil
}

// Resolve marks one finding resolved.
func (s *Store) Resolve(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE leak_findings SET status = ?, updated_at = ? WHERE id = ?", StatusResolved, s.stamp(), id); err != nil {
		return fmt.Errorf("resolving a leak finding: %w", err)
	}
	return nil
}

// unseen lists the ids of kind's unresolved non-history findings not seen since runStart, in
// environments read reports as read.
func (s *Store) unseen(ctx context.Context, kind string, read func(kind, envID string) bool, runStart string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, environment_id FROM leak_findings
		WHERE history = 0 AND status <> 'resolved' AND last_seen < ? AND kind = ? LIMIT 1000`, runStart, kind)
	if err != nil {
		return nil, fmt.Errorf("listing unseen leak findings: %w", err)
	}
	defer closeRows(rows)
	var ids []string
	for rows.Next() {
		var id, env string
		if err := rows.Scan(&id, &env); err != nil {
			return nil, fmt.Errorf("scanning an unseen leak finding: %w", err)
		}
		if read(kind, env) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating unseen leak findings: %w", err)
	}
	return ids, nil
}

// FindingFilter narrows the findings list.
type FindingFilter struct {
	EnvironmentID string
	Status        string
	SecretID      string
}

const findingColumns = `id, COALESCE(secret_id, ''), source_id, external_ref, secret_version, variant, kind, environment_id, resource_type, resource_id,
	resource_name, location, class, status, history, first_seen, last_seen, ack_by, ack_reason, COALESCE(ack_at, '')`

func scanFinding(row interface{ Scan(...any) error }) (Finding, error) {
	var f Finding
	var loc string
	var history int
	if err := row.Scan(&f.ID, &f.SecretID, &f.SourceID, &f.ExternalRef, &f.SecretVersion, &f.Variant, &f.Kind, &f.EnvironmentID, &f.ResourceType,
		&f.ResourceID, &f.ResourceName, &loc, &f.Class, &f.Status, &history, &f.FirstSeen, &f.LastSeen,
		&f.AckBy, &f.AckReason, &f.AckAt); err != nil {
		return f, err
	}
	f.History = history == 1
	if err := json.Unmarshal([]byte(loc), &f.Location); err != nil {
		f.Location = Location{}
	}
	return f, nil
}

// findingBatch is the keyset-paged read size: one batch is filtered for access, then the next
// continues after its last row, so no row is out of reach however many precede it.
const findingBatch = 500

// FindingCursor is the (last_seen, id) position a batch continues after; the zero value starts at the top.
type FindingCursor struct {
	LastSeen string
	ID       string
	set      bool
}

// Findings lists the first 1000 findings matching filter, newest sighting first. It serves
// the alert reader; the page uses FindingsAfter so access filtering never sees a truncated set.
func (s *Store) Findings(ctx context.Context, filter FindingFilter) ([]Finding, error) {
	rows, _, err := s.FindingsAfter(ctx, filter, nil, FindingCursor{}, 1000)
	return rows, err
}

// FindingEnvironments lists the distinct environments holding findings that match filter.
func (s *Store) FindingEnvironments(ctx context.Context, filter FindingFilter) ([]string, error) {
	where, args := findingWhere(filter, nil, FindingCursor{})
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT environment_id FROM leak_findings"+where+" ORDER BY environment_id LIMIT 1000", args...) //nolint:gosec // where is fixed predicates with bound arguments
	if err != nil {
		return nil, fmt.Errorf("listing leak finding environments: %w", err)
	}
	defer closeRows(rows)
	var out []string
	for rows.Next() {
		var env string
		if err := rows.Scan(&env); err != nil {
			return nil, fmt.Errorf("scanning a leak finding environment: %w", err)
		}
		out = append(out, env)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating leak finding environments: %w", err)
	}
	return out, nil
}

func findingWhere(filter FindingFilter, envs []string, after FindingCursor) (string, []any) {
	where := " WHERE 1 = 1"
	var args []any
	if filter.EnvironmentID != "" {
		where += " AND environment_id = ?"
		args = append(args, filter.EnvironmentID)
	}
	if envs != nil {
		if len(envs) == 0 {
			return " WHERE 1 = 0", nil
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(envs)), ",")
		where += " AND environment_id IN (" + marks + ")"
		for _, e := range envs {
			args = append(args, e)
		}
	}
	if filter.Status != "" {
		where += " AND status = ?"
		args = append(args, filter.Status)
	}
	if filter.SecretID != "" {
		where += " AND secret_id = ?"
		args = append(args, filter.SecretID)
	}
	if after.set {
		where += " AND (last_seen < ? OR (last_seen = ? AND id > ?))"
		args = append(args, after.LastSeen, after.LastSeen, after.ID)
	}
	return where, args
}

// FindingsAfter reads up to limit findings after the cursor, newest sighting first, restricted to
// envs when it is non-nil, and returns the cursor of the last row for the next call.
func (s *Store) FindingsAfter(ctx context.Context, filter FindingFilter, envs []string, after FindingCursor, limit int) ([]Finding, FindingCursor, error) {
	where, args := findingWhere(filter, envs, after)
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, "SELECT "+findingColumns+" FROM leak_findings"+where+" ORDER BY last_seen DESC, id LIMIT ?", args...) //nolint:gosec // where is fixed predicates with bound arguments
	if err != nil {
		return nil, after, fmt.Errorf("listing leak findings: %w", err)
	}
	defer closeRows(rows)
	out := []Finding{}
	for rows.Next() {
		f, err := scanFinding(rows)
		if err != nil {
			return nil, after, fmt.Errorf("scanning a leak finding: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, after, fmt.Errorf("iterating leak findings: %w", err)
	}
	if n := len(out); n > 0 {
		after = FindingCursor{LastSeen: out[n-1].LastSeen, ID: out[n-1].ID, set: true}
	}
	return out, after, nil
}

// FindingByID reads one finding.
func (s *Store) FindingByID(ctx context.Context, id string) (Finding, error) {
	f, err := scanFinding(s.db.QueryRowContext(ctx, "SELECT "+findingColumns+" FROM leak_findings WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrFindingNotFound
	}
	if err != nil {
		return f, fmt.Errorf("reading a leak finding: %w", err)
	}
	return f, nil
}

// Acknowledge records who accepted a finding and why.
func (s *Store) Acknowledge(ctx context.Context, id, userID, reason string) error {
	now := s.stamp()
	res, err := s.db.ExecContext(ctx, `UPDATE leak_findings SET status = ?, ack_by = ?, ack_reason = ?, ack_at = ?, updated_at = ?
		WHERE id = ?`, StatusAcknowledged, userID, reason, now, now, id)
	if err != nil {
		return fmt.Errorf("acknowledging a leak finding: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrFindingNotFound
	}
	return nil
}
