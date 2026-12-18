// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ErrRunActive refuses a second re-encryption run while one is still running.
var ErrRunActive = errors.New("encryptionkeys: a re-encryption run is already in progress")

// ErrRunGone means the run's own rows vanished or closed under the worker (a restore replaced the
// database): the batch rolls back and the run stops, so nothing is sealed under a key the restored
// ring may not hold.
var ErrRunGone = errors.New("encryptionkeys: the re-encryption run no longer exists")

// ErrRotationRace means another node rotated the data key between our read and our write;
// that node's key is active and nothing was changed here.
var ErrRotationRace = errors.New("encryptionkeys: the data key was rotated concurrently")

// Run status values; a running run holds the single `running` active_slot.
const (
	RunRunning = "running"
	RunDone    = "done"
)

// Run is one re-encryption pass over every registered and discovered column.
type Run struct {
	ID                string
	Status            string
	Reason            string
	Total             int64
	Done              int64
	Failed            int64
	PluginUnconverted int64
	SkippedTables     int64
	StartedAt         time.Time
	FinishedAt        *time.Time
}

const runColumns = `id, status, reason, total, done, failed, plugin_unconverted, skipped_tables, started_at, finished_at`

func scanRun(row interface{ Scan(dest ...any) error }) (*Run, error) {
	var r Run
	var started string
	var finished sql.NullString
	if err := row.Scan(&r.ID, &r.Status, &r.Reason, &r.Total, &r.Done, &r.Failed, &r.PluginUnconverted, &r.SkippedTables, &started, &finished); err != nil {
		return nil, err
	}
	r.StartedAt = parseTime(started)
	if finished.Valid && finished.String != "" {
		t := parseTime(finished.String)
		r.FinishedAt = &t
	}
	return &r, nil
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// RunningRun returns the run in progress, or nil; a run left running by a crash is resumed.
func (s *Store) RunningRun(ctx context.Context) (*Run, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM encryption_rekey_runs WHERE status = ? LIMIT 1`, RunRunning))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the running re-encryption run: %w", err)
	}
	return r, nil
}

// LatestRun returns the most recently started run, or nil when none ever ran.
func (s *Store) LatestRun(ctx context.Context) (*Run, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM encryption_rekey_runs ORDER BY started_at DESC, id DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the latest re-encryption run: %w", err)
	}
	return r, nil
}

// createRun inserts a running run; the unique active_slot makes a concurrent second one fail.
func (s *Store) createRun(ctx context.Context, reason string, now time.Time) (*Run, error) {
	id := xid.New().String()
	ts := formatTime(now)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO encryption_rekey_runs (id, status, reason, active_slot, started_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, RunRunning, reason, RunRunning, ts, ts, ts); err != nil {
		if running, rerr := s.RunningRun(ctx); rerr == nil && running != nil {
			return nil, ErrRunActive
		}
		return nil, fmt.Errorf("creating re-encryption run: %w", err)
	}
	return &Run{ID: id, Status: RunRunning, Reason: reason, StartedAt: parseTime(ts)}, nil
}

// setRunTotals records the run's estimated workload and the plugin tables it cannot walk.
func (s *Store) setRunTotals(ctx context.Context, runID string, total int64, skipped int, now time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE encryption_rekey_runs SET total = ?, skipped_tables = ?, updated_at = ? WHERE id = ?`,
		total, skipped, formatTime(now), runID); err != nil {
		return fmt.Errorf("recording re-encryption totals: %w", err)
	}
	return nil
}

// finishRun closes the run and frees the running slot for the next one.
func (s *Store) finishRun(ctx context.Context, runID string, now time.Time) error {
	ts := formatTime(now)
	res, err := s.db.ExecContext(ctx,
		`UPDATE encryption_rekey_runs SET status = ?, active_slot = id, finished_at = ?, updated_at = ? WHERE id = ?`,
		RunDone, ts, ts, runID)
	if err != nil {
		return fmt.Errorf("finishing re-encryption run: %w", err)
	}
	if db.RowsAffected(res) != 1 {
		return ErrRunGone
	}
	return nil
}

// progress is one column's saved position within a run.
type progress struct {
	cursor   string
	finished bool
}

func progressKey(table, column string) string { return table + "\x00" + column }

// runProgress returns the saved position of every column the run has started.
func (s *Store) runProgress(ctx context.Context, runID string) (map[string]progress, error) {
	// No LIMIT: one row per swept column of this run, and a resume needs every one.
	rows, err := s.db.QueryContext(ctx,
		`SELECT table_name, column_name, last_row_id, finished_at FROM encryption_rekey_progress WHERE run_id = ?`, runID)
	if err != nil {
		return nil, fmt.Errorf("reading re-encryption progress: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	out := map[string]progress{}
	for rows.Next() {
		var table, column, cursor string
		var finished sql.NullString
		if err := rows.Scan(&table, &column, &cursor, &finished); err != nil {
			return nil, fmt.Errorf("scanning re-encryption progress: %w", err)
		}
		out[progressKey(table, column)] = progress{cursor: cursor, finished: finished.Valid && finished.String != ""}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading re-encryption progress: %w", err)
	}
	return out, nil
}

// ensureProgress creates the column's progress row the first time the run reaches it.
func (s *Store) ensureProgress(ctx context.Context, runID string, r Rule, now time.Time) error {
	ts := formatTime(now)
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM encryption_rekey_progress WHERE run_id = ? AND table_name = ? AND column_name = ?`,
		runID, r.Table, r.Value).Scan(&n); err != nil {
		return fmt.Errorf("reading re-encryption progress: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO encryption_rekey_progress (id, run_id, table_name, column_name, last_row_id, created_at, updated_at) VALUES (?, ?, ?, ?, '', ?, ?)`,
		xid.New().String(), runID, r.Table, r.Value, ts, ts); err != nil {
		return fmt.Errorf("creating re-encryption progress: %w", err)
	}
	return nil
}

// finishProgress marks a column done for the run, so a resume skips it.
func (s *Store) finishProgress(ctx context.Context, runID string, r Rule, now time.Time) error {
	ts := formatTime(now)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE encryption_rekey_progress SET finished_at = ?, updated_at = ? WHERE run_id = ? AND table_name = ? AND column_name = ?`,
		ts, ts, runID, r.Table, r.Value); err != nil {
		return fmt.Errorf("finishing re-encryption progress: %w", err)
	}
	return nil
}

// unreadableColumn stands for every column of a table the sweep could not describe, so the status
// page's first failed table.column names it as `<table>.*`.
const unreadableColumn = "*"

// recordUnreadable records, once per run, a plugin table the sweep passed over: a finished progress
// row with one failure and one more failure on the run, in one transaction.
func (s *Store) recordUnreadable(ctx context.Context, runID, table string, now time.Time) error {
	ts := formatTime(now)
	return db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO encryption_rekey_progress (id, run_id, table_name, column_name, last_row_id, failed, finished_at, created_at, updated_at) VALUES (?, ?, ?, ?, '', 1, ?, ?, ?)`,
			xid.New().String(), runID, table, unreadableColumn, ts, ts, ts); err != nil {
			return fmt.Errorf("recording an unreadable table: %w", err)
		}
		res, err := tx.ExecContext(ctx, `UPDATE encryption_rekey_runs SET failed = failed + 1, updated_at = ? WHERE id = ?`, ts, runID)
		if err != nil {
			return fmt.Errorf("recording an unreadable table: %w", err)
		}
		if db.RowsAffected(res) != 1 {
			return ErrRunGone
		}
		return nil
	})
}

// batchCounts is what one batch adds to its column and run counters.
type batchCounts struct {
	done, failed, unconverted int64
}

// saveBatch records a batch's position and counters inside the batch's own transaction, so a
// crash either keeps the batch's writes and its position together or loses both.
func saveBatch(ctx context.Context, tx *sql.Tx, runID string, r Rule, cursor string, c batchCounts, now time.Time) error {
	ts := formatTime(now)
	res, err := tx.ExecContext(ctx,
		`UPDATE encryption_rekey_progress SET last_row_id = ?, done = done + ?, failed = failed + ?, updated_at = ? WHERE run_id = ? AND table_name = ? AND column_name = ?`,
		cursor, c.done, c.failed, ts, runID, r.Table, r.Value)
	if err != nil {
		return fmt.Errorf("saving re-encryption progress: %w", err)
	}
	if db.RowsAffected(res) != 1 {
		return ErrRunGone
	}
	res, err = tx.ExecContext(ctx,
		`UPDATE encryption_rekey_runs SET done = done + ?, failed = failed + ?, plugin_unconverted = plugin_unconverted + ?, updated_at = ? WHERE id = ? AND status = ?`,
		c.done, c.failed, c.unconverted, ts, runID, RunRunning)
	if err != nil {
		return fmt.Errorf("saving re-encryption counters: %w", err)
	}
	if db.RowsAffected(res) != 1 {
		return ErrRunGone
	}
	return nil
}

// retiringKey is a data key that no longer seals new values and waits for its values to move.
type retiringKey struct {
	kid        string
	cleanSince *time.Time
}

// retiringKeys returns every data key in the retiring state with its first clean sweep time.
func (s *Store) retiringKeys(ctx context.Context) ([]retiringKey, error) {
	// No LIMIT: the retire check must see every retiring key; there are a handful at most.
	rows, err := s.db.QueryContext(ctx,
		`SELECT kid, clean_since FROM encryption_keys WHERE kind = ? AND state = ? ORDER BY created_at, kid`,
		string(encryption.KindData), encryption.StateRetiring)
	if err != nil {
		return nil, fmt.Errorf("reading retiring keys: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []retiringKey
	for rows.Next() {
		var k retiringKey
		var clean sql.NullString
		if err := rows.Scan(&k.kid, &clean); err != nil {
			return nil, fmt.Errorf("scanning retiring key: %w", err)
		}
		if clean.Valid && clean.String != "" {
			t := parseTime(clean.String)
			k.cleanSince = &t
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading retiring keys: %w", err)
	}
	return out, nil
}

// setCleanSince starts (t set) or resets (t nil) a retiring key's clean window.
func (s *Store) setCleanSince(ctx context.Context, kid string, t *time.Time, now time.Time) error {
	var v any
	if t != nil {
		v = formatTime(*t)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE encryption_keys SET clean_since = ?, updated_at = ? WHERE kid = ? AND state = ?`,
		v, formatTime(now), kid, encryption.StateRetiring); err != nil {
		return fmt.Errorf("recording the clean sweep of a retiring key: %w", err)
	}
	return nil
}

// retireKey moves a retiring key to retired; the wrapped key stays so old backups still open.
func (s *Store) retireKey(ctx context.Context, kid string, now time.Time) error {
	ts := formatTime(now)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE encryption_keys SET state = ?, active_slot = kid, clean_since = NULL, retired_at = ?, updated_at = ? WHERE kid = ? AND state = ?`,
		encryption.StateRetired, ts, ts, kid, encryption.StateRetiring); err != nil {
		return fmt.Errorf("retiring key: %w", err)
	}
	return nil
}

// rotateData stores a new active data key and moves the current one to retiring in one
// transaction; the old active key is named, so a concurrent rotation cannot retire ours.
func (s *Store) rotateData(ctx context.Context, newKey encryption.WrappedKey, now time.Time) error {
	ts := formatTime(now)
	return db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		var oldKid string
		if err := tx.QueryRowContext(ctx,
			`SELECT kid FROM encryption_keys WHERE kind = ? AND state = ?`,
			string(encryption.KindData), encryption.StateActive).Scan(&oldKid); err != nil {
			return fmt.Errorf("reading the active data key: %w", err)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE encryption_keys SET state = ?, active_slot = kid, clean_since = NULL, updated_at = ? WHERE kid = ? AND state = ?`,
			encryption.StateRetiring, ts, oldKid, encryption.StateActive)
		if err != nil {
			return fmt.Errorf("retiring the active data key: %w", err)
		}
		if db.RowsAffected(res) != 1 {
			return ErrRotationRace
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO encryption_keys (id, kid, kind, wrapped, state, active_slot, created_at, updated_at, activated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), newKey.Kid, string(encryption.KindData), newKey.Wrapped, encryption.StateActive,
			string(encryption.KindData), ts, ts, ts); err != nil {
			return fmt.Errorf("storing the new data key: %w", err)
		}
		return nil
	})
}
