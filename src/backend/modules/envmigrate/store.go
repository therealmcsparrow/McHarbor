// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrNotFound is returned for a migration or item id that does not exist.
var ErrNotFound = errors.New("envmigrate: migration not found")

// store is the data layer of env_migrations and env_migration_items.
type store struct{ db *sql.DB }

const migrationColumns = `id, source_env, target_env, mode, status, auto_rollback, deep_verify, plan,
	COALESCE(created_by, ''), COALESCE(created_by_name, ''), created_at, COALESCE(started_by, ''),
	COALESCE(started_by_name, ''), COALESCE(started_at, ''),
	COALESCE(finished_at, ''), COALESCE(committed_containers, ''), COALESCE(committed_volumes, ''), COALESCE(last_error, '')`

const itemColumns = `id, kind, ref, group_key, position, status, bytes_total, bytes_done, src_files, dst_files,
	verify, COALESCE(error, ''), COALESCE(started_at, ''), COALESCE(finished_at, '')`

// create inserts a planned migration with its items in one transaction.
func (s *store) create(ctx context.Context, m *Migration) (err error) {
	raw, err := json.Marshal(m.Plan)
	if err != nil {
		return fmt.Errorf("encoding the plan: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting the plan write: %w", err)
	}
	defer func() {
		if err != nil {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = errors.Join(err, rbErr)
			}
		}
	}()
	if _, err = tx.ExecContext(ctx, `INSERT INTO env_migrations (id, source_env, target_env, mode, status, auto_rollback,
		deep_verify, plan, created_by, created_by_name, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.SourceEnv, m.TargetEnv, m.Mode, m.Status, boolInt(m.AutoRollback), boolInt(m.DeepVerify), string(raw),
		nullable(m.CreatedBy), nullable(m.CreatedByName), m.CreatedAt); err != nil {
		return fmt.Errorf("saving the migration: %w", err)
	}
	// bounded by the plan's items
	for _, it := range m.Items {
		verify, mErr := json.Marshal(it.Verify)
		if mErr != nil {
			return fmt.Errorf("encoding item verification: %w", mErr)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO env_migration_items (id, migration_id, kind, ref, group_key, position,
			status, bytes_total, verify) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.ID, m.ID, it.Kind, it.Ref, it.GroupKey, it.Position, it.Status, it.BytesTotal, string(verify)); err != nil {
			return fmt.Errorf("saving a migration item: %w", err)
		}
	}
	return tx.Commit()
}

func scanMigration(row interface{ Scan(...any) error }) (*Migration, error) {
	var m Migration
	var autoRollback, deep int
	var plan string
	if err := row.Scan(&m.ID, &m.SourceEnv, &m.TargetEnv, &m.Mode, &m.Status, &autoRollback, &deep, &plan,
		&m.CreatedBy, &m.CreatedByName, &m.CreatedAt, &m.StartedBy, &m.StartedByName, &m.StartedAt, &m.FinishedAt, &m.CommittedContainers,
		&m.CommittedVolumes, &m.LastError); err != nil {
		return nil, err
	}
	m.AutoRollback, m.DeepVerify = autoRollback == 1, deep == 1
	if err := json.Unmarshal([]byte(plan), &m.Plan); err != nil {
		return nil, fmt.Errorf("decoding the plan of %s: %w", m.ID, err)
	}
	return &m, nil
}

// get loads a migration with its items in run order.
func (s *store) get(ctx context.Context, id string) (*Migration, error) {
	m, err := scanMigration(s.db.QueryRowContext(ctx, `SELECT `+migrationColumns+` FROM env_migrations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading migration %s: %w", id, err)
	}
	m.Items, err = s.items(ctx, id)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *store) items(ctx context.Context, migrationID string) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemColumns+` FROM env_migration_items
		WHERE migration_id = ? ORDER BY position, id LIMIT 1000`, migrationID)
	if err != nil {
		return nil, fmt.Errorf("loading migration items: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Item{}
	for rows.Next() {
		var it Item
		var verify string
		if err := rows.Scan(&it.ID, &it.Kind, &it.Ref, &it.GroupKey, &it.Position, &it.Status, &it.BytesTotal,
			&it.BytesDone, &it.SrcFiles, &it.DstFiles, &verify, &it.Error, &it.StartedAt, &it.FinishedAt); err != nil {
			return nil, fmt.Errorf("reading a migration item: %w", err)
		}
		if err := json.Unmarshal([]byte(verify), &it.Verify); err != nil {
			return nil, fmt.Errorf("decoding item %s verification: %w", it.ID, err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// list returns the newest migrations touching envID (either end), or all when envID is empty.
func (s *store) list(ctx context.Context, envID string) ([]Migration, error) {
	query := `SELECT ` + migrationColumns + ` FROM env_migrations`
	var args []any
	if envID != "" {
		query += ` WHERE source_env = ? OR target_env = ?`
		args = append(args, envID, envID)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing migrations: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Migration{}
	for rows.Next() {
		m, err := scanMigration(rows)
		if err != nil {
			return nil, err
		}
		m.Items = []Item{}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// pending returns the migrations a worker must drive: running ones, and cancelled ones whose
// rollback has not finished.
func (s *store) pending(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM env_migrations
		WHERE status = 'running' OR (status = 'cancelled' AND finished_at IS NULL) ORDER BY created_at LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("listing migrations to drive: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading a migration to drive: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// activeFor reports a planned, running or paused migration other than exceptID that uses envID at
// either end, so two runs never move the same environment at once.
func (s *store) activeFor(ctx context.Context, envID, exceptID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM env_migrations WHERE id <> ? AND status IN ('running','paused')
		AND (source_env = ? OR target_env = ? )`, exceptID, envID, envID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("checking for an active migration: %w", err)
	}
	return n > 0, nil
}

// setStatus moves a migration from one of from to to; it reports false when the row was in none of them.
func (s *store) setStatus(ctx context.Context, id, to string, from ...string) (bool, error) {
	args := []any{to, id}
	query := `UPDATE env_migrations SET status = ? WHERE id = ?`
	if len(from) > 0 {
		//nolint:gosec // G202: only "?" placeholders are appended; every status is bound
		query += ` AND status IN (?` + strings.Repeat(",?", len(from)-1) + `)`
		for _, f := range from {
			args = append(args, f)
		}
	}
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("changing migration status: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// cancel marks a migration cancelled and clears finished_at, which is what queues its rollback for the
// worker; a migration whose source containers were committed, or that is already closed, is left alone.
// It is also refused while a commit or a manual rollback holds the operation lock, and once a commit
// removed anything from the old host (source_touched), in the same statement, so a cancel can never
// slip in between a commit's removals and its bookkeeping.
func (s *store) cancel(ctx context.Context, id string, stale time.Duration) (bool, error) {
	// SQL identifier: dbEpoch and lockFree are constant expressions chosen by driver; values are bound.
	//nolint:gosec // G202: constant per-driver expressions, every value is a bound parameter
	res, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET status = 'cancelled', finished_at = NULL
		WHERE id = ? AND committed_containers IS NULL AND source_touched = 0 AND `+lockFree()+`
		AND status IN ('planned','running','paused','done','failed')`, id, staleSeconds(stale))
	if err != nil {
		return false, fmt.Errorf("cancelling migration %s: %w", id, err)
	}
	return db.RowsAffected(res) > 0, nil
}

// dbEpoch is the database's own clock in Unix seconds. Staleness is judged by it alone, so cluster
// nodes whose clocks drift apart still agree on when a holder stopped beating.
func dbEpoch() string {
	switch db.DriverOf() {
	case db.DriverPostgres:
		return `CAST(EXTRACT(EPOCH FROM CURRENT_TIMESTAMP) AS BIGINT)`
	case db.DriverMySQL:
		return `UNIX_TIMESTAMP()`
	case db.DriverMSSQL:
		return `DATEDIFF_BIG(SECOND, '1970-01-01', SYSUTCDATETIME())`
	default:
		return `CAST(strftime('%s', 'now') AS INTEGER)`
	}
}

// lockFree is the condition "nobody holds the operation lock, or its holder's last heartbeat is older
// than the bound number of seconds by the database clock".
func lockFree() string {
	return `(op_lock IS NULL OR op_lock_beat IS NULL OR op_lock_beat < ` + dbEpoch() + ` - ?)`
}

func staleSeconds(d time.Duration) int64 { return int64(d / time.Second) }

// lockOp takes the migration's operation lock for a commit step or a manual rollback under token, which
// is unique per acquisition. A lock whose holder stopped beating is taken over. False: a live holder has it.
func (s *store) lockOp(ctx context.Context, id, token string, stale time.Duration) (bool, error) {
	// SQL identifier: dbEpoch and lockFree are constant expressions chosen by driver; values are bound.
	//nolint:gosec // G202: constant per-driver expressions, every value is a bound parameter
	res, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET op_lock = ?, op_lock_beat = `+dbEpoch()+`
		WHERE id = ? AND `+lockFree(), token, id, staleSeconds(stale))
	if err != nil {
		return false, fmt.Errorf("locking migration %s: %w", id, err)
	}
	return db.RowsAffected(res) > 0, nil
}

// beatOp refreshes the holder's heartbeat, only while the lock is still its own token.
func (s *store) beatOp(ctx context.Context, id, token string) (bool, error) {
	// SQL identifier: dbEpoch is a constant expression chosen by driver; values are bound.
	//nolint:gosec // G202: constant per-driver expression, every value is a bound parameter
	res, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET op_lock_beat = `+dbEpoch()+`
		WHERE id = ? AND op_lock = ?`, id, token)
	if err != nil {
		return false, fmt.Errorf("refreshing the lock of migration %s: %w", id, err)
	}
	return db.RowsAffected(res) > 0, nil
}

// ownsOp reports whether token still holds the migration's operation lock.
func (s *store) ownsOp(ctx context.Context, id, token string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM env_migrations WHERE id = ? AND op_lock = ?`, id, token).Scan(&n); err != nil {
		return false, fmt.Errorf("checking the lock of migration %s: %w", id, err)
	}
	return n > 0, nil
}

// markTouched records at once that a commit step removed something from the old host, so a crash
// before the step's bookkeeping still leaves the cancel refused. It is not owner-checked on purpose:
// the flag only ever makes the migration more cautious, and a holder that lost its lock after a
// removal must still leave the fact behind for the next one.
func (s *store) markTouched(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET source_touched = 1 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("recording a removal for migration %s: %w", id, err)
	}
	return nil
}

// locks returns every held operation lock (migration id to value).
func (s *store) locks(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, op_lock FROM env_migrations WHERE op_lock IS NOT NULL LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing migration locks: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := map[string]string{}
	for rows.Next() {
		var id, value string
		if err := rows.Scan(&id, &value); err != nil {
			return nil, fmt.Errorf("reading a migration lock: %w", err)
		}
		out[id] = value
	}
	return out, rows.Err()
}

// dropLock clears exactly the lock value given; item marks and source_touched are left as they are.
func (s *store) dropLock(ctx context.Context, id, value string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET op_lock = NULL WHERE id = ? AND op_lock = ?`, id, value); err != nil {
		return fmt.Errorf("releasing an orphaned lock of migration %s: %w", id, err)
	}
	return nil
}

// unlockOp releases token's operation lock and, when the step removed anything from the old host,
// records source_touched in the same statement. ErrLockLost: another holder has it now, left untouched.
func (s *store) unlockOp(ctx context.Context, id, token string, touched bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET op_lock = NULL, op_lock_beat = NULL,
		source_touched = CASE WHEN ? = 1 THEN 1 ELSE source_touched END WHERE id = ? AND op_lock = ?`,
		boolInt(touched), id, token)
	if err != nil {
		return fmt.Errorf("unlocking migration %s: %w", id, err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrLockLost
	}
	return nil
}

// markStarted stamps the user who started the run (the one it acts as) and, the first time, started_at.
func (s *store) markStarted(ctx context.Context, id, at string, user Actor) error {
	_, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET started_at = COALESCE(started_at, ?), started_by = ?,
		started_by_name = ? WHERE id = ?`, at, nullable(user.ID), nullable(user.Username), id)
	if err != nil {
		return fmt.Errorf("stamping the start: %w", err)
	}
	return nil
}

// finish records a run's final status, time and last error.
func (s *store) finish(ctx context.Context, id, status, at, lastError string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET status = ?, finished_at = ?, last_error = ? WHERE id = ?`,
		status, at, nullable(lastError), id)
	if err != nil {
		return fmt.Errorf("finishing migration %s: %w", id, err)
	}
	return nil
}

// savePlan rewrites the plan JSON (the run records the maintenance it entered there).
func (s *store) savePlan(ctx context.Context, id string, p Plan) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encoding the plan: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET plan = ? WHERE id = ?`, string(raw), id); err != nil {
		return fmt.Errorf("saving the plan: %w", err)
	}
	return nil
}

// markCommitted stamps a commit step while token holds the lock; column is one of the two commit
// columns, never caller input. ErrLockLost: the lock moved on and nothing was recorded.
func (s *store) markCommitted(ctx context.Context, id, token, column, at string) error {
	if column != "committed_containers" && column != "committed_volumes" {
		return fmt.Errorf("unknown commit column %q", column)
	}
	// SQL identifier: column is one of the two constant names checked above.
	//nolint:gosec // G202: column is one of two constant names checked above; the values are bound
	res, err := s.db.ExecContext(ctx, `UPDATE env_migrations SET `+column+` = ? WHERE id = ? AND op_lock = ?`, at, id, token)
	if err != nil {
		return fmt.Errorf("recording the commit: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrLockLost
	}
	return nil
}

// saveItem writes an item's progress, verification and error. With a non-empty token the write lands
// only while that token holds the migration's operation lock, and ErrLockLost says it did not.
func (s *store) saveItem(ctx context.Context, it *Item, migrationID, token string) error {
	verify, err := json.Marshal(it.Verify)
	if err != nil {
		return fmt.Errorf("encoding item verification: %w", err)
	}
	query := `UPDATE env_migration_items SET status = ?, bytes_total = ?, bytes_done = ?,
		src_files = ?, dst_files = ?, verify = ?, error = ?, started_at = ?, finished_at = ? WHERE id = ?`
	args := []any{it.Status, it.BytesTotal, it.BytesDone, it.SrcFiles, it.DstFiles, string(verify), nullable(it.Error),
		nullable(it.StartedAt), nullable(it.FinishedAt), it.ID}
	if token != "" {
		query += ` AND EXISTS (SELECT 1 FROM env_migrations WHERE id = ? AND op_lock = ?)`
		args = append(args, migrationID, token)
	}
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("saving item %s: %w", it.ID, err)
	}
	if token != "" && db.RowsAffected(res) == 0 {
		return ErrLockLost
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
