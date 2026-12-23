// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// How a master change is carried out, and where it stands.
const (
	// MasterChangeLive replaced the key file in the data directory while McHarbor ran.
	MasterChangeLive = "live"
	// MasterChangePrepared waits for the operator to put the new key in place and restart.
	MasterChangePrepared = "prepared"

	masterChangePending   = "pending"
	masterChangeDone      = "done"
	masterChangeCancelled = "cancelled"

	masterNodeReady = "ready"
	masterNodeDone  = "done"
)

// masterChangeRow is one encryption_master_changes row; Check recognises the new key without holding it.
type masterChangeRow struct {
	ID        string
	Mode      string
	Status    string
	Check     string
	CreatedAt string
}

// latestMasterChange returns the newest change, or nil when none was ever made.
func (s *Store) latestMasterChange(ctx context.Context) (*masterChangeRow, error) {
	var r masterChangeRow
	err := s.db.QueryRowContext(ctx, `SELECT id, mode, status, master_check, created_at FROM encryption_master_changes
		ORDER BY created_at DESC, id DESC LIMIT 1`).Scan(&r.ID, &r.Mode, &r.Status, &r.Check, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the master key change: %w", err)
	}
	return &r, nil
}

func (s *Store) insertMasterChangeTx(ctx context.Context, tx *sql.Tx, r masterChangeRow, actor string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM encryption_master_nodes`); err != nil {
		return fmt.Errorf("clearing the servers of an earlier master key change: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO encryption_master_changes (id, mode, status, master_check, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, r.ID, r.Mode, r.Status, r.Check, actor, r.CreatedAt, r.CreatedAt); err != nil {
		return fmt.Errorf("storing the master key change: %w", err)
	}
	return nil
}

// closeMasterChange moves a pending change to status and reports whether this call did it, so of two
// nodes that see the last server follow only one audits and rotates.
func closeMasterChange(ctx context.Context, x execer, id, status string, now time.Time) (bool, error) {
	at := now.UTC().Format(time.RFC3339Nano)
	res, err := x.ExecContext(ctx, `UPDATE encryption_master_changes SET status = ?, finished_at = ?, updated_at = ? WHERE id = ? AND status = ?`,
		status, at, at, id, masterChangePending)
	if err != nil {
		return false, fmt.Errorf("closing the master key change: %w", err)
	}
	return db.RowsAffected(res) == 1, nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// markMasterNode records where nodeID stands in changeID.
func (s *Store) markMasterNode(ctx context.Context, nodeID, changeID, state string, now time.Time) error {
	at := now.UTC().Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO encryption_master_nodes (id, change_id, state, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET change_id = excluded.change_id, state = excluded.state, updated_at = excluded.updated_at`,
		nodeID, changeID, state, at, at); err != nil {
		return fmt.Errorf("recording this server's master key state: %w", err)
	}
	return nil
}

// masterNodes returns node id -> state for changeID.
func (s *Store) masterNodes(ctx context.Context, changeID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, state FROM encryption_master_nodes WHERE change_id = ? LIMIT 1000`, changeID)
	if err != nil {
		return nil, fmt.Errorf("reading the servers' master key states: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	out := map[string]string{}
	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return nil, fmt.Errorf("scanning a server's master key state: %w", err)
		}
		out[id] = state
	}
	return out, rows.Err()
}
