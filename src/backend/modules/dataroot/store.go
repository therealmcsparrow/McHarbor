// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Store is the data layer of the dataroot module.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store over db.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func now() string { return time.Now().UTC().Format(time.RFC3339) }

const rowColumns = `id, environment_id, data_root, grace_hours, suggested_root, suggested_platform,
	applied_root, applied_at, last_error_code, check_fs_type, check_free_bytes, checked_at, created_at, updated_at`

const allocationColumns = `id, environment_id, name, kind, ref, path, COALESCE(released_at, ''), created_at, updated_at`

func scanRow(row interface{ Scan(...any) error }) (Row, error) {
	var r Row
	err := row.Scan(&r.ID, &r.EnvironmentID, &r.DataRoot, &r.GraceHours, &r.SuggestedRoot, &r.SuggestedPlatform,
		&r.AppliedRoot, &r.AppliedAt, &r.LastErrorCode, &r.CheckFsType, &r.CheckFreeBytes, &r.CheckedAt, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

func scanAllocation(row interface{ Scan(...any) error }) (Allocation, error) {
	var a Allocation
	err := row.Scan(&a.ID, &a.EnvironmentID, &a.Name, &a.Kind, &a.Ref, &a.Path, &a.ReleasedAt, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

// Get returns envID's row, or ErrNotFound when the environment never had a root or suggestion.
func (s *Store) Get(ctx context.Context, envID string) (Row, error) {
	r, err := scanRow(s.db.QueryRowContext(ctx, `SELECT `+rowColumns+` FROM environment_data_roots WHERE environment_id = ?`, envID))
	if errors.Is(err, sql.ErrNoRows) {
		return Row{}, ErrNotFound
	}
	if err != nil {
		return Row{}, fmt.Errorf("reading the data root of %s: %w", envID, err)
	}
	return r, nil
}

// Put stores the resolved root and grace for envID, creating the row on first use and
// keeping any stored suggestion; an empty root clears the setting.
func (s *Store) Put(ctx context.Context, envID, root string, graceHours int) (Row, error) {
	if graceHours < 0 || graceHours > MaxGraceHours {
		return Row{}, ErrInvalidGrace
	}
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO environment_data_roots (id, environment_id, data_root, grace_hours, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(environment_id) DO UPDATE SET data_root = excluded.data_root, grace_hours = excluded.grace_hours, updated_at = excluded.updated_at`,
		xid.New().String(), envID, root, graceHours, ts, ts); err != nil {
		return Row{}, fmt.Errorf("storing the data root of %s: %w", envID, err)
	}
	return s.Get(ctx, envID)
}

// SetSuggestion records what the agent's hello proposed; it never touches the stored root,
// because a suggestion is applied only by an explicit Put.
func (s *Store) SetSuggestion(ctx context.Context, envID, root, platform string) error {
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO environment_data_roots (id, environment_id, suggested_root, suggested_platform, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(environment_id) DO UPDATE SET suggested_root = excluded.suggested_root, suggested_platform = excluded.suggested_platform, updated_at = excluded.updated_at`,
		xid.New().String(), envID, root, platform, ts, ts); err != nil {
		return fmt.Errorf("storing the data root suggestion of %s: %w", envID, err)
	}
	return nil
}

// SetApplied records what the agent confirmed (appliedRoot, with a timestamp) or why it did
// not (errCode); an environment with no row is left alone.
func (s *Store) SetApplied(ctx context.Context, envID, appliedRoot, errCode string) error {
	ts := now()
	applied := ""
	if appliedRoot != "" {
		applied = ts
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE environment_data_roots SET applied_root = ?, applied_at = ?, last_error_code = ?, updated_at = ? WHERE environment_id = ?`,
		appliedRoot, applied, errCode, ts, envID); err != nil {
		return fmt.Errorf("recording the applied data root of %s: %w", envID, err)
	}
	return nil
}

// SetCheck stores the filesystem type and free bytes the last validation of the committed root
// read, so reports can show a reading without probing the host; an environment with no row is left alone.
func (s *Store) SetCheck(ctx context.Context, envID, fsType string, freeBytes int64) error {
	ts := now()
	if _, err := s.db.ExecContext(ctx, `UPDATE environment_data_roots SET check_fs_type = ?, check_free_bytes = ?, checked_at = ?, updated_at = ? WHERE environment_id = ?`,
		fsType, freeBytes, ts, ts, envID); err != nil {
		return fmt.Errorf("recording the data root check of %s: %w", envID, err)
	}
	return nil
}

// LiveAllocations counts the workload folders of envID that a live workload still owns.
func (s *Store) LiveAllocations(ctx context.Context, envID string) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM data_root_allocations WHERE environment_id = ? AND (released_at IS NULL OR released_at = '')`, envID).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting allocations of %s: %w", envID, err)
	}
	return n, nil
}

// ListWithRoot returns every environment that has a root set, for the start-up replay.
func (s *Store) ListWithRoot(ctx context.Context) ([]Row, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+rowColumns+` FROM environment_data_roots WHERE data_root <> '' ORDER BY environment_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing data roots: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []Row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a data root: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Allocations lists every allocation of envID, released ones included.
func (s *Store) Allocations(ctx context.Context, envID string) ([]Allocation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+allocationColumns+` FROM data_root_allocations WHERE environment_id = ? ORDER BY name LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing allocations of %s: %w", envID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []Allocation
	for rows.Next() {
		a, err := scanAllocation(rows)
		if err != nil {
			return nil, fmt.Errorf("reading an allocation: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Claim takes a.Name on envID in one transaction. A live owner, or a released folder of another
// kind, refuses with a NameTakenError; a released folder of the same kind is reclaimed and
// reported as reused. The unique (environment, name) key makes a concurrent loser fail the same way.
//
// The transaction reads before it writes, so a rival that commits in between leaves it a stale
// snapshot (SQLITE_BUSY_SNAPSHOT), which busy_timeout cannot wait out. It is re-run whole, and
// the second pass then sees the winner's row and refuses with NameTakenError.
func (s *Store) Claim(ctx context.Context, envID string, a Allocation) (Allocation, bool, error) {
	var (
		got    Allocation
		reused bool
	)
	err := coredb.RetryOnBusy(ctx, 8, func() error {
		var err error
		got, reused, err = s.claimOnce(ctx, envID, a)
		return err
	})
	return got, reused, err
}

func (s *Store) claimOnce(ctx context.Context, envID string, a Allocation) (Allocation, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Allocation{}, false, fmt.Errorf("claiming %s: %w", a.Name, err)
	}
	defer closeutil.Rollback(tx)
	existing, err := scanAllocation(tx.QueryRowContext(ctx, `SELECT `+allocationColumns+` FROM data_root_allocations WHERE environment_id = ? AND name = ?`, envID, a.Name))
	ts := now()
	switch {
	case errors.Is(err, sql.ErrNoRows):
		a.ID, a.EnvironmentID, a.ReleasedAt, a.CreatedAt, a.UpdatedAt = xid.New().String(), envID, "", ts, ts
		res, err := tx.ExecContext(ctx, `INSERT INTO data_root_allocations (id, environment_id, name, kind, ref, path, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(environment_id, name) DO NOTHING`,
			a.ID, envID, a.Name, a.Kind, a.Ref, a.Path, ts, ts)
		if err != nil {
			return Allocation{}, false, fmt.Errorf("claiming %s: %w", a.Name, err)
		}
		if coredb.RowsAffected(res) == 0 {
			owner, err := scanAllocation(tx.QueryRowContext(ctx, `SELECT `+allocationColumns+` FROM data_root_allocations WHERE environment_id = ? AND name = ?`, envID, a.Name))
			if err != nil {
				return Allocation{}, false, fmt.Errorf("claiming %s: %w", a.Name, err)
			}
			return Allocation{}, false, &NameTakenError{Owner: owner}
		}
		return a, false, commit(tx)
	case err != nil:
		return Allocation{}, false, fmt.Errorf("claiming %s: %w", a.Name, err)
	case existing.ReleasedAt == "" || existing.Kind != a.Kind:
		return Allocation{}, false, &NameTakenError{Owner: existing}
	}
	res, err := tx.ExecContext(ctx, `UPDATE data_root_allocations SET ref = ?, path = ?, released_at = NULL, updated_at = ? WHERE id = ? AND released_at IS NOT NULL`,
		a.Ref, a.Path, ts, existing.ID)
	if err != nil {
		return Allocation{}, false, fmt.Errorf("reclaiming %s: %w", a.Name, err)
	}
	if coredb.RowsAffected(res) == 0 {
		return Allocation{}, false, &NameTakenError{Owner: existing}
	}
	existing.Ref, existing.Path, existing.ReleasedAt, existing.UpdatedAt = a.Ref, a.Path, "", ts
	return existing, true, commit(tx)
}

func commit(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing an allocation: %w", err)
	}
	return nil
}

// Release marks a live allocation released without touching its folder; it reports false when
// there was nothing live to release.
func (s *Store) Release(ctx context.Context, envID, name string) (bool, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `UPDATE data_root_allocations SET released_at = ?, updated_at = ? WHERE environment_id = ? AND name = ? AND released_at IS NULL`, ts, ts, envID, name)
	if err != nil {
		return false, fmt.Errorf("releasing %s: %w", name, err)
	}
	return coredb.RowsAffected(res) > 0, nil
}

// ReleaseKind is Release limited to an allocation of kind, so a workload can never free a folder
// another kind of workload holds; it reports false when nothing live of that kind matched.
func (s *Store) ReleaseKind(ctx context.Context, envID, kind, name string) (bool, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `UPDATE data_root_allocations SET released_at = ?, updated_at = ? WHERE environment_id = ? AND name = ? AND kind = ? AND released_at IS NULL`, ts, ts, envID, name, kind)
	if err != nil {
		return false, fmt.Errorf("releasing %s: %w", name, err)
	}
	return coredb.RowsAffected(res) > 0, nil
}

// RepointAllocation moves the allocation of name on envID from one path to another, only while it
// still names from, so a folder the move switched records where its data now lives (gate G3).
func (s *Store) RepointAllocation(ctx context.Context, envID, name, from, to string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE data_root_allocations SET path = ?, updated_at = ?
		WHERE environment_id = ? AND name = ? AND path = ?`, to, now(), envID, name, from); err != nil {
		return fmt.Errorf("repointing allocation %s of %s: %w", name, envID, err)
	}
	return nil
}

// Allocation returns envID's allocation of name, with false when the folder was never allocated.
func (s *Store) Allocation(ctx context.Context, envID, name string) (Allocation, bool, error) {
	a, err := scanAllocation(s.db.QueryRowContext(ctx, `SELECT `+allocationColumns+` FROM data_root_allocations
		WHERE environment_id = ? AND name = ?`, envID, name))
	if errors.Is(err, sql.ErrNoRows) {
		return Allocation{}, false, nil
	}
	if err != nil {
		return Allocation{}, false, fmt.Errorf("reading allocation %s of %s: %w", name, envID, err)
	}
	return a, true, nil
}
