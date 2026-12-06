// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"time"
)

// The states a followed data root is in. Pending means a data-root move delegated the
// relocation to this plugin and has not switched yet, and rolled back means its health window
// failed and the roots went back: in both the root must not decide where anything lives,
// because the data is at the old locations.
const (
	dataRootApplied     = "applied"
	dataRootNotApplied  = "not_applied"
	dataRootPendingMove = "pending_move"
	dataRootRolledBack  = "rolled_back"
	// dataRootMoveRequired: the host moved the root without compute while compute still keeps
	// guests or images at its locations, so only a move with compute ticked may re-root it.
	dataRootMoveRequired = "move_required"
)

// Why a followed root is not applied; the frontend translates each one.
const (
	reasonGuestsRunning = "guests_running"
	reasonAgentRefused  = "agent_refused"
	reasonNoAgent       = "no_agent"
	// reasonRootCleared: the host cleared the root while compute still keeps guests or images
	// under it, so the old root keeps deciding until a move with compute ticked relocates them.
	reasonRootCleared = "root_cleared"
)

// DataRootFollow is the environment's data root as this plugin last heard it, and whether
// the host took the compute locations under it.
type DataRootFollow struct {
	Path         string `json:"path"`
	PreviousRoot string `json:"previousRoot,omitempty"`
	MoveID       string `json:"moveId,omitempty"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
	LastError    string `json:"lastError,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

// activeDataRoot is the root that decides an environment's locations, or "" while there
// is none, a delegated move has not switched yet, it was rolled back, or compute was not moved.
func activeDataRoot(row *DataRootFollow) string {
	if row == nil || heldFollowState(row.State) {
		return ""
	}
	return row.Path
}

// heldFollowState reports a row whose data still lives at the old locations; only the move
// that owns it, or a new root the host announces outside a replay, may change it.
func heldFollowState(state string) bool {
	return state == dataRootPendingMove || state == dataRootRolledBack || state == dataRootMoveRequired
}

// dataRootRow reads one environment's followed root, nil when it has none.
func (s *Service) dataRootRow(ctx context.Context, envID string) (*DataRootFollow, error) {
	rows, err := s.db.Query(ctx, `
		SELECT data_root, COALESCE(previous_root, ''), COALESCE(move_id, ''), state,
		       COALESCE(reason, ''), COALESCE(last_error, ''), updated_at
		  FROM plugin_addon_compute_data_roots
		 WHERE environment_id = ? LIMIT 1`, envID)
	if err != nil {
		return nil, fmt.Errorf("reading the data root for %s: %w", envID, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var out DataRootFollow
	if err := rows.Scan(&out.Path, &out.PreviousRoot, &out.MoveID, &out.State,
		&out.Reason, &out.LastError, &out.UpdatedAt); err != nil {
		return nil, fmt.Errorf("scanning the data root for %s: %w", envID, err)
	}
	return &out, rows.Err()
}

// activeDataRoots maps every environment whose locations follow a data root to that root.
func (s *Service) activeDataRoots(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.Query(ctx, `
		SELECT environment_id, data_root FROM plugin_addon_compute_data_roots
		 WHERE state NOT IN (?, ?, ?) ORDER BY environment_id LIMIT ?`,
		dataRootPendingMove, dataRootRolledBack, dataRootMoveRequired, maxRows)
	if err != nil {
		return nil, fmt.Errorf("listing data roots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var env, root string
		if err := rows.Scan(&env, &root); err != nil {
			return nil, fmt.Errorf("scanning data roots: %w", err)
		}
		out[env] = root
	}
	return out, rows.Err()
}

// saveDataRootRow stores what the host said about an environment's root.
func (s *Service) saveDataRootRow(ctx context.Context, envID string, row DataRootFollow) error {
	now := time.Now().UTC().Format(time.RFC3339)
	existing, err := s.dataRootRow(ctx, envID)
	if err != nil {
		return err
	}
	if existing == nil {
		_, err = s.db.Exec(ctx, `
			INSERT INTO plugin_addon_compute_data_roots
			       (environment_id, data_root, previous_root, move_id, state, reason, last_error, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			envID, row.Path, row.PreviousRoot, row.MoveID, row.State, row.Reason, row.LastError, now)
	} else {
		_, err = s.db.Exec(ctx, `
			UPDATE plugin_addon_compute_data_roots
			   SET data_root = ?, previous_root = ?, move_id = ?, state = ?, reason = ?,
			       last_error = ?, updated_at = ?
			 WHERE environment_id = ?`,
			row.Path, row.PreviousRoot, row.MoveID, row.State, row.Reason, row.LastError, now, envID)
	}
	if err != nil {
		return fmt.Errorf("storing the data root for %s: %w", envID, err)
	}
	return nil
}

// setDataRootState records whether the host took the locations under the followed root.
func (s *Service) setDataRootState(ctx context.Context, envID, state, reason, lastError string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE plugin_addon_compute_data_roots
		   SET state = ?, reason = ?, last_error = ?, updated_at = ?
		 WHERE environment_id = ?`,
		state, reason, lastError, time.Now().UTC().Format(time.RFC3339), envID)
	if err != nil {
		return fmt.Errorf("recording the data root state for %s: %w", envID, err)
	}
	return nil
}

// removeDataRootRow forgets an environment's root once the host clears it.
func (s *Service) removeDataRootRow(ctx context.Context, envID string) error {
	if _, err := s.db.Exec(ctx, `
		DELETE FROM plugin_addon_compute_data_roots WHERE environment_id = ?`, envID); err != nil {
		return fmt.Errorf("removing the data root for %s: %w", envID, err)
	}
	return nil
}
