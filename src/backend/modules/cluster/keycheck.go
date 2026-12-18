// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"
)

const keyCheckName = "encryption_key_check"

// keyCheckValue is the fixed input the stored digest is made of; readiness.go hashes the same text.
const keyCheckValue = "mcharbor-key-check"

// ErrEncryptionKeyMismatch means this node's data-encryption key is not the one
// the database was written with, so every encrypted column would read as garbage.
var ErrEncryptionKeyMismatch = errors.New("cluster: this node's encryption key does not match the database")

// KeyHasher is the slice of the encryption service the check needs: a keyed digest
// that proves which key is loaded without ever storing the key.
type KeyHasher interface {
	StableHash(value string) string
}

// legacyHasher is the optional pre-ring digest, keyed by the raw master key; only the boot check
// asks for it, so the readiness gate keeps comparing against the current digest alone.
type legacyHasher interface {
	LegacyStableHash(value string) string
}

// previousLegacyHasher is the optional pre-ring digest under ENCRYPTION_KEY_PREVIOUS ("" when unset),
// so a row written before a configured master change is accepted once and moved to the current digest.
type previousLegacyHasher interface {
	LegacyStableHashPrevious(value string) string
}

// legacyDigestMatches reports whether stored is this node's pre-ring digest, under the current or the
// configured previous master (fromPrevious), while the current digest differs: the boot that rewrites it.
func legacyDigestMatches(enc KeyHasher, stored, digest string) (match, fromPrevious bool) {
	if lh, ok := enc.(legacyHasher); ok {
		if legacy := lh.LegacyStableHash(keyCheckValue); legacy != digest && stored == legacy {
			return true, false
		}
	}
	if ph, ok := enc.(previousLegacyHasher); ok {
		if prev := ph.LegacyStableHashPrevious(keyCheckValue); prev != "" && prev != digest && stored == prev {
			return true, true
		}
	}
	return false, false
}

// KeyCheckResult says what VerifyEncryptionKey found, so the caller decides whether a
// mismatch is fatal for its deployment.
type KeyCheckResult struct {
	Recorded bool
	Match    bool
	// Migrated means the row held the pre-ring digest and was rewritten to the ring digest.
	Migrated bool
	// MigratedFromPrevious means the row held ENCRYPTION_KEY_PREVIOUS's digest: a master change the
	// caller logs, since values sealed with that key still have to move.
	MigratedFromPrevious bool
}

// VerifyEncryptionKey records a digest of the key on first boot and compares it on
// every later one; reset overwrites the digest after a deliberate key change.
func VerifyEncryptionKey(ctx context.Context, db *sql.DB, enc KeyHasher, reset bool) (KeyCheckResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	digest := enc.StableHash(keyCheckValue)
	var stored string
	err := db.QueryRowContext(ctx, `SELECT value FROM cluster_state WHERE name = ?`, keyCheckName).Scan(&stored)
	now := time.Now().UTC().Format(time.RFC3339)
	legacyMatch, fromPrevious := legacyDigestMatches(enc, stored, digest)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := db.ExecContext(ctx, `INSERT INTO cluster_state (id, name, value, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			xid.New().String(), keyCheckName, digest, now, now); err != nil {
			return KeyCheckResult{}, fmt.Errorf("cluster: recording key check: %w", err)
		}
		return KeyCheckResult{Recorded: true, Match: true}, nil
	case err != nil:
		return KeyCheckResult{}, fmt.Errorf("cluster: reading key check: %w", err)
	case stored == digest:
		return KeyCheckResult{Match: true}, nil
	case legacyMatch:
		// Conditional on the old value, so two nodes migrating at once both see one rewrite.
		if _, err := db.ExecContext(ctx, `UPDATE cluster_state SET value = ?, updated_at = ? WHERE name = ? AND value = ?`, digest, now, keyCheckName, stored); err != nil {
			return KeyCheckResult{}, fmt.Errorf("cluster: migrating key check: %w", err)
		}
		return KeyCheckResult{Match: true, Migrated: true, MigratedFromPrevious: fromPrevious}, nil
	case reset:
		if _, err := db.ExecContext(ctx, `UPDATE cluster_state SET value = ?, updated_at = ? WHERE name = ?`, digest, now, keyCheckName); err != nil {
			return KeyCheckResult{}, fmt.Errorf("cluster: resetting key check: %w", err)
		}
		return KeyCheckResult{Recorded: true, Match: true}, nil
	}
	return KeyCheckResult{}, ErrEncryptionKeyMismatch
}
