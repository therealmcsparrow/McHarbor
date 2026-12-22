// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// NodeAlive is how long after its last heartbeat a node still counts as running.
const NodeAlive = 45 * time.Second

// NodeRow is one node's seal state as it last reported it, with the key others encrypt to.
type NodeRow struct {
	ID          string
	State       State
	Method      string
	Reason      string
	BootID      string
	Pub         string
	MAC         string
	Since       time.Time
	HeartbeatAt time.Time
	// PayloadFrom is the public key of the node that left a payload here; empty without one.
	PayloadFrom string
	Payload     string
}

// Alive reports whether the node reported within NodeAlive of now.
func (n NodeRow) Alive(now time.Time) bool { return now.Sub(n.HeartbeatAt) <= NodeAlive }

const nodeColumns = `id, state, method, reason, boot_id, handover_pub, handover_mac, state_since, heartbeat_at, handover_pub_from, handover_payload`

func scanNode(scan func(...any) error) (NodeRow, error) {
	var n NodeRow
	var state, since, beat string
	if err := scan(&n.ID, &state, &n.Method, &n.Reason, &n.BootID, &n.Pub, &n.MAC, &since, &beat, &n.PayloadFrom, &n.Payload); err != nil {
		return NodeRow{}, err
	}
	n.State, n.Since, n.HeartbeatAt = State(state), parseStamp(since), parseStamp(beat)
	return n, nil
}

// Nodes returns every node that ever reported a seal state.
func (s *Store) Nodes(ctx context.Context) ([]NodeRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+nodeColumns+` FROM seal_node_state ORDER BY id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("reading node seal states: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []NodeRow
	for rows.Next() {
		n, err := scanNode(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scanning node seal state: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading node seal states: %w", err)
	}
	return out, nil
}

// Beat records that this node runs, in which state and with which key. A payload left for a previous
// process, or for a node that is unsealed by now, is dropped.
func (s *Store) Beat(ctx context.Context, key *NodeKey, state State) error {
	now := s.stamp()
	res, err := s.db.ExecContext(ctx, `UPDATE seal_node_state SET state = ?, handover_pub = ?, handover_mac = ?, heartbeat_at = ?, updated_at = ?,
		handover_payload = CASE WHEN boot_id = ? AND 'sealed' = ? THEN handover_payload ELSE '' END,
		handover_pub_from = CASE WHEN boot_id = ? AND 'sealed' = ? THEN handover_pub_from ELSE '' END, boot_id = ? WHERE id = ?`,
		string(state), key.Public(), key.MAC(), now, now, key.BootID, string(state), key.BootID, string(state), key.BootID, key.NodeID)
	if err != nil {
		return fmt.Errorf("recording the seal heartbeat: %w", err)
	}
	if db.RowsAffected(res) > 0 {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO seal_node_state (id, state, boot_id, handover_pub, handover_mac, state_since, heartbeat_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, key.NodeID, string(state), key.BootID, key.Public(), key.MAC(), now, now, now, now); err != nil {
		return fmt.Errorf("recording the seal heartbeat: %w", err)
	}
	return nil
}

// LeaveHandover stores payload for one sealed process of peer, only while the seal is still the one and
// the generation the payload was made for: a "seal now" that commits first wins.
func (s *Store) LeaveHandover(ctx context.Context, peer NodeRow, fromNode, fromPub, payload string, cfg Config) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE seal_node_state SET handover_from = ?, handover_pub_from = ?, handover_payload = ?, updated_at = ?
		WHERE id = ? AND boot_id = ? AND state = ? AND EXISTS (SELECT 1 FROM seal_config WHERE id = ? AND state = ? AND seal_id = ? AND seal_generation = ?)`,
		fromNode, fromPub, payload, s.stamp(), peer.ID, peer.BootID, string(StateSealed), ConfigRowID, string(ConfigEnabled), cfg.SealID, cfg.SealGeneration)
	if err != nil {
		return false, fmt.Errorf("storing the handover: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// TakeHandover returns and clears the payload left for this process, if any.
func (s *Store) TakeHandover(ctx context.Context, key *NodeKey) (NodeRow, bool, error) {
	n, err := scanNode(s.db.QueryRowContext(ctx, `SELECT `+nodeColumns+` FROM seal_node_state WHERE id = ? AND boot_id = ? AND handover_payload <> ''`, key.NodeID, key.BootID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return NodeRow{}, false, nil
	}
	if err != nil {
		return NodeRow{}, false, fmt.Errorf("reading the handover: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE seal_node_state SET handover_payload = '', handover_pub_from = '', handover_from = '' WHERE id = ?`, key.NodeID); err != nil {
		return NodeRow{}, false, fmt.Errorf("clearing the handover: %w", err)
	}
	return n, true, nil
}

// ShareSession is the one open quorum of a seal, seen by every node; the shares themselves are only in the
// owner's memory, or encrypted to it on their way there.
type ShareSession struct {
	ID        string
	SealID    string
	Purpose   string
	Owner     string
	Have      int
	Need      int
	ExpiresAt time.Time
}

func shareSessionID(sealID string) string { return "shares-" + sealID }

// OpenShareSession returns the open session of sealID, making want the session when there is none; the
// fixed row id lets only one of two nodes that start at once become the owner.
func (s *Store) OpenShareSession(ctx context.Context, sealID string, want *ShareSession) (ShareSession, bool, error) {
	id := shareSessionID(sealID)
	if want != nil {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM seal_share_submissions WHERE session_id IN (SELECT id FROM seal_share_sessions WHERE seal_id <> ? OR expires_at < ?)`, sealID, s.stamp()); err != nil {
			return ShareSession{}, false, fmt.Errorf("deleting expired shares: %w", err)
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM seal_share_sessions WHERE seal_id <> ? OR expires_at < ?`, sealID, s.stamp()); err != nil {
			return ShareSession{}, false, fmt.Errorf("deleting expired share sessions: %w", err)
		}
		now := s.stamp()
		if _, err := s.db.ExecContext(ctx, `INSERT INTO seal_share_sessions (id, seal_id, purpose, params, owner_node_id, owner_pub, share_threshold, status, expires_at, created_at, updated_at)
			VALUES (?, ?, ?, '0', ?, '', ?, 'open', ?, ?, ?) ON CONFLICT(id) DO NOTHING`,
			id, sealID, want.Purpose, want.Owner, want.Need, want.ExpiresAt.UTC().Format(time.RFC3339Nano), now, now); err != nil {
			return ShareSession{}, false, fmt.Errorf("opening a share session: %w", err)
		}
	}
	out := ShareSession{ID: id, SealID: sealID}
	var expires, have string
	err := s.db.QueryRowContext(ctx, `SELECT purpose, owner_node_id, params, share_threshold, expires_at FROM seal_share_sessions WHERE id = ?`, id).
		Scan(&out.Purpose, &out.Owner, &have, &out.Need, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareSession{}, false, nil
	}
	if err != nil {
		return ShareSession{}, false, fmt.Errorf("reading the share session: %w", err)
	}
	if out.ExpiresAt = parseStamp(expires); !s.now().Before(out.ExpiresAt) {
		return ShareSession{}, false, nil
	}
	if out.Have, err = strconv.Atoi(have); err != nil {
		return ShareSession{}, false, fmt.Errorf("reading the share session: %w", err)
	}
	var underway int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM seal_share_submissions WHERE session_id = ?`, id).Scan(&underway); err != nil {
		return ShareSession{}, false, fmt.Errorf("counting shares underway: %w", err)
	}
	out.Have += underway
	return out, true, nil
}

// CountShares records how many shares the owner holds, for the progress other nodes show.
func (s *Store) CountShares(ctx context.Context, sealID string, have int) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE seal_share_sessions SET params = ?, updated_at = ? WHERE id = ?`, strconv.Itoa(have), s.stamp(), shareSessionID(sealID)); err != nil {
		return fmt.Errorf("recording the share count: %w", err)
	}
	return nil
}

// CloseShareSession ends the open session, whoever owns it, with every share still on its way.
func (s *Store) CloseShareSession(ctx context.Context, sealID string) error {
	for _, q := range []string{`DELETE FROM seal_share_submissions WHERE session_id = ?`, `DELETE FROM seal_share_sessions WHERE id = ?`} {
		if _, err := s.db.ExecContext(ctx, q, shareSessionID(sealID)); err != nil {
			return fmt.Errorf("closing the share session: %w", err)
		}
	}
	return nil
}

// ErrShareUnderway refuses a share number that is already on its way to the owner.
var ErrShareUnderway = errors.New("unseal: this share is already on its way")

// SendShare leaves a share, encrypted to the owner, for the owner to collect.
func (s *Store) SendShare(ctx context.Context, sealID string, index int, senderPub, payload, node string) error {
	now := s.stamp()
	res, err := s.db.ExecContext(ctx, `INSERT INTO seal_share_submissions (id, session_id, share_index, sender_pub, payload, receiving_node, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(session_id, share_index) DO NOTHING`, NewID(), shareSessionID(sealID), index, senderPub, payload, node, now, now)
	if err != nil {
		return fmt.Errorf("sending the share to its node: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrShareUnderway
	}
	return nil
}

// SentShare is one share waiting for the owner.
type SentShare struct {
	ID, SenderPub, Payload string
}

// CollectShares returns and deletes the shares waiting for the owner of sealID's session.
func (s *Store) CollectShares(ctx context.Context, sealID string) ([]SentShare, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, sender_pub, payload FROM seal_share_submissions WHERE session_id = ? ORDER BY created_at, id LIMIT 1000`, shareSessionID(sealID))
	if err != nil {
		return nil, fmt.Errorf("collecting shares: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []SentShare
	for rows.Next() {
		var sh SentShare
		if err := rows.Scan(&sh.ID, &sh.SenderPub, &sh.Payload); err != nil {
			return nil, fmt.Errorf("scanning a share: %w", err)
		}
		out = append(out, sh)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collecting shares: %w", err)
	}
	return out, nil
}

// DropShare deletes one collected share.
func (s *Store) DropShare(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM seal_share_submissions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting a collected share: %w", err)
	}
	return nil
}
