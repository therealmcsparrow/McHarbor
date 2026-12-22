// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package encryptionkeys owns the encryption key ring: the wrapped data and HMAC keys in the
// database, loading them into the shared encryption.Service at boot, and keeping nodes in sync.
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

// Store reads and writes the encryption_keys rows; it never sees a raw key, only wrapped ones.
type Store struct {
	db *sql.DB
	// rewrapHook runs after each re-wrapped row inside the rewrap transaction; a test seam that
	// fails it to prove a crash mid-rewrap rolls every row back.
	rewrapHook func(i int) error
}

// ErrRewrapRace means a ring row changed between our read and our re-wrap (another node re-wrapped
// or rotated); nothing was written, and the caller loads what is stored.
var ErrRewrapRace = errors.New("encryptionkeys: the key ring changed during the master re-wrap")

// RewrapKeys stores re-wrapped keys in one transaction, each a compare-and-swap on the wrapped value
// read before (old, by kid), so a crash or a concurrent change leaves the ring as it was.
func (s *Store) RewrapKeys(ctx context.Context, old map[string]string, keys []encryption.WrappedKey) error {
	if len(keys) == 0 {
		return nil
	}
	return db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		return s.RewrapKeysTx(ctx, tx, old, keys)
	})
}

// RewrapKeysTx is RewrapKeys inside the caller's transaction, so the vault seal moves the ring to a
// new master in the same commit as its envelopes; any row that changed meanwhile fails the whole tx.
func (s *Store) RewrapKeysTx(ctx context.Context, tx *sql.Tx, old map[string]string, keys []encryption.WrappedKey) error {
	now := time.Now().UTC().Format(time.RFC3339)
	for i, k := range keys {
		prev, ok := old[k.Kid]
		if !ok {
			return fmt.Errorf("re-wrapping key %q: no stored value to replace", k.Kid)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE encryption_keys SET wrapped = ?, updated_at = ? WHERE kid = ? AND wrapped = ?`,
			k.Wrapped, now, k.Kid, prev)
		if err != nil {
			return fmt.Errorf("re-wrapping %s key: %w", k.Kind, err)
		}
		if db.RowsAffected(res) != 1 {
			return ErrRewrapRace
		}
		if s.rewrapHook != nil {
			if err := s.rewrapHook(i); err != nil {
				return err
			}
		}
	}
	return nil
}

// NewStore returns a Store over database.
func NewStore(database *sql.DB) *Store {
	return &Store{db: database}
}

// Keys returns every ring row, retired ones included, because a retired key still opens values in
// older backups and secret history.
func (s *Store) Keys(ctx context.Context) ([]encryption.WrappedKey, error) {
	// No LIMIT: the ring must hold every key or values sealed under a missing one stop decrypting.
	rows, err := s.db.QueryContext(ctx, `SELECT kid, kind, wrapped, state FROM encryption_keys ORDER BY created_at, kid`)
	if err != nil {
		return nil, fmt.Errorf("reading encryption keys: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var keys []encryption.WrappedKey
	for rows.Next() {
		var k encryption.WrappedKey
		var kind string
		if err := rows.Scan(&k.Kid, &kind, &k.Wrapped, &k.State); err != nil {
			return nil, fmt.Errorf("scanning encryption key: %w", err)
		}
		k.Kind = encryption.KeyKind(kind)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading encryption keys: %w", err)
	}
	return keys, nil
}

// KeyInfo is one ring row as the status page shows it: never the wrapped key.
type KeyInfo struct {
	Kid         string  `json:"kid"`
	Kind        string  `json:"kind"`
	State       string  `json:"state"`
	CreatedAt   string  `json:"createdAt"`
	ActivatedAt *string `json:"activatedAt,omitempty"`
	RetiredAt   *string `json:"retiredAt,omitempty"`
}

// KeyInfos lists every ring row without its wrapped key, oldest first.
func (s *Store) KeyInfos(ctx context.Context) ([]KeyInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT kid, kind, state, created_at, activated_at, retired_at FROM encryption_keys ORDER BY created_at, kid LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("reading encryption keys: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	out := []KeyInfo{}
	for rows.Next() {
		var k KeyInfo
		var activated, retired sql.NullString
		if err := rows.Scan(&k.Kid, &k.Kind, &k.State, &k.CreatedAt, &activated, &retired); err != nil {
			return nil, fmt.Errorf("scanning encryption key: %w", err)
		}
		if activated.Valid && activated.String != "" {
			k.ActivatedAt = &activated.String
		}
		if retired.Valid && retired.String != "" {
			k.RetiredAt = &retired.String
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading encryption keys: %w", err)
	}
	return out, nil
}

// firstFailedColumn names the first column (table.column) whose values failed in run, or "".
func (s *Store) firstFailedColumn(ctx context.Context, runID string) (string, error) {
	var table, column string
	err := s.db.QueryRowContext(ctx,
		`SELECT table_name, column_name FROM encryption_rekey_progress WHERE run_id = ? AND failed > 0 ORDER BY created_at, id LIMIT 1`,
		runID).Scan(&table, &column)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the failed re-encryption columns: %w", err)
	}
	return table + "." + column, nil
}

// legacyOwnerID is the placeholder account migration 066 seeds into every database, fresh ones too.
const legacyOwnerID = "__legacy_owner__"

// holdsDataQueries each find one row that only exists once an install has been used: a real account
// (the setup wizard makes the first), an environment, or a vault secret.
var holdsDataQueries = []string{
	`SELECT id FROM users WHERE id <> ? LIMIT 1`,
	`SELECT id FROM environments LIMIT 1`,
	`SELECT id FROM secrets LIMIT 1`,
}

// HoldsData reports whether the database belongs to an install that has been used, which decides
// whether a missing ring is a fresh install (create it) or an upgrade (wait for the operator's switch).
func (s *Store) HoldsData(ctx context.Context) (bool, error) {
	for i, q := range holdsDataQueries {
		var args []any
		if i == 0 {
			args = append(args, legacyOwnerID)
		}
		var id string
		err := s.db.QueryRowContext(ctx, q, args...).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("checking whether the install holds data: %w", err)
		}
		return true, nil
	}
	return false, nil
}

// activeSlot is the value of the UNIQUE active_slot column: the kind for the one active key of that
// kind, the key's own kid otherwise. Kids are 20-character xids, so they never equal a kind. A plain
// NOT NULL UNIQUE key works on every driver, where a partial index is skipped on MySQL and a nullable
// unique column rejects a second NULL on SQL Server. Every state change must rewrite this column.
func activeSlot(k encryption.WrappedKey) string {
	if k.State == encryption.StateActive {
		return string(k.Kind)
	}
	return k.Kid
}

// InsertKeys stores keys in one transaction, so a ring is never half written; the unique
// active_slot key makes a second node's concurrent first ring fail as a whole.
func (s *Store) InsertKeys(ctx context.Context, keys []encryption.WrappedKey) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting key ring transaction: %w", err)
	}
	defer db.RollbackTx(tx)
	now := time.Now().UTC().Format(time.RFC3339)
	for _, k := range keys {
		var activated any
		if k.State == encryption.StateActive {
			activated = now
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO encryption_keys (id, kid, kind, wrapped, state, active_slot, created_at, updated_at, activated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), k.Kid, string(k.Kind), k.Wrapped, k.State, activeSlot(k), now, now, activated); err != nil {
			return fmt.Errorf("storing %s key: %w", k.Kind, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing key ring: %w", err)
	}
	return nil
}
