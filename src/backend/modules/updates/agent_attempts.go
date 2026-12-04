// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// attemptStore is the cluster-wide record of which agent was last asked to update, to which
// version, by which node. Every node sweeps its own agents and the operator's sweep reaches
// all of them, so an in-memory record let two nodes ask the same agent at once.
type attemptStore struct {
	db   *sql.DB
	node string
}

func newAttemptStore(database *sql.DB, node string) *attemptStore {
	return &attemptStore{db: database, node: node}
}

// recent reports whether envID was asked to move to version within the retry backoff.
func (s *attemptStore) recent(ctx context.Context, envID, version string, now time.Time) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_update_attempts
		WHERE environment_id = ? AND version = ? AND attempted_at >= ?`,
		envID, version, now.Add(-agentUpdateRetryBackoff).UnixMilli()).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("reading the agent update attempt for %s: %w", envID, err)
	}
	return count > 0, nil
}

// claimUnforcedSQL takes the row unless the same version was asked within the retry backoff.
const claimUnforcedSQL = `UPDATE agent_update_attempts
		SET version = ?, node_id = ?, attempted_at = ?, updated_at = ?
		WHERE environment_id = ? AND (version <> ? OR attempted_at < ?)`

// claimForcedSQL takes the row unless another node's request is still in its acknowledgement window.
const claimForcedSQL = `UPDATE agent_update_attempts
		SET version = ?, node_id = ?, attempted_at = ?, updated_at = ?
		WHERE environment_id = ? AND (node_id = ? OR attempted_at < ?)`

const claimInsertSQL = `INSERT INTO agent_update_attempts
		(id, environment_id, version, node_id, attempted_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`

const claimExistsSQL = `SELECT COUNT(*) FROM agent_update_attempts WHERE environment_id = ?`

// claimStatements lists every statement claim runs, so a test can put each through the
// dialect rewriter.
func claimStatements() []string {
	return []string{claimUnforcedSQL, claimForcedSQL, claimInsertSQL, claimExistsSQL}
}

// claim records an attempt for envID at version and reports whether this node won it. An
// unforced claim loses to the same version asked within the retry backoff; a forced one loses
// only to another node's request still within its acknowledgement window, since the agent
// cannot run two replacements at once.
//
// It is a conditional UPDATE, then an INSERT when no row exists, rather than an upsert with a
// WHERE: MySQL and SQL Server have no such form. The UPDATE re-evaluates its WHERE against the
// committed row on every dialect, so two nodes cannot both take an existing row; two nodes
// inserting the first row collide on the unique environment_id, and the loser sees the row.
func (s *attemptStore) claim(ctx context.Context, envID, version string, now time.Time, force bool) (bool, error) {
	stamp := now.UTC().Format(time.RFC3339)
	query, guard, cutoff := claimUnforcedSQL, version, now.Add(-agentUpdateRetryBackoff).UnixMilli()
	if force {
		query, guard, cutoff = claimForcedSQL, s.node, now.Add(-agentUpdateAckTimeout).UnixMilli()
	}
	res, err := s.db.ExecContext(ctx, query, version, s.node, now.UnixMilli(), stamp, envID, guard, cutoff)
	if err != nil {
		return false, fmt.Errorf("claiming the agent update attempt for %s: %w", envID, err)
	}
	if db.RowsAffected(res) > 0 {
		return true, nil
	}
	res, insertErr := s.db.ExecContext(ctx, claimInsertSQL,
		xid.New().String(), envID, version, s.node, now.UnixMilli(), stamp, stamp)
	if insertErr == nil {
		return db.RowsAffected(res) > 0, nil
	}
	var count int
	if err := s.db.QueryRowContext(ctx, claimExistsSQL, envID).Scan(&count); err != nil {
		return false, fmt.Errorf("claiming the agent update attempt for %s: %w", envID, errors.Join(insertErr, err))
	}
	if count > 0 {
		return false, nil
	}
	return false, fmt.Errorf("recording the agent update attempt for %s: %w", envID, insertErr)
}

// ShareAttempts makes "recently attempted" cluster-wide through database, with node naming
// this node's claims. Without it the record stays in this process, as on a single node.
func (u *AgentUpdater) ShareAttempts(database *sql.DB, node string) {
	if database == nil {
		return
	}
	u.mu.Lock()
	u.shared = newAttemptStore(database, node)
	u.mu.Unlock()
}

// markAttempt records an attempt already made outside the sweep (an agent return), here and
// in the shared record, so no node's sweep sends a second request behind it.
func (u *AgentUpdater) markAttempt(ctx context.Context, envID, version string) {
	if !u.claimAttempt(ctx, envID, version, true) {
		u.mu.Lock()
		u.attempted[envID] = agentAttempt{version: version, at: time.Now()}
		u.mu.Unlock()
	}
}
