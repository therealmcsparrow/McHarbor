// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func ringService(t *testing.T, master string, withRing bool) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	if !withRing {
		return enc
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	return enc
}

// TestKeyCheckMigratedAndLegacyAcceptedOnce guards the upgrade: the row written with the raw-master
// digest is accepted once the ring is loaded and rewritten to the ring digest, after which the
// legacy digest (a node still on the raw master) and a wrong master are both refused.
func TestKeyCheckMigratedAndLegacyAcceptedOnce(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	other := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))

	legacy := ringService(t, master, false)
	if r, err := VerifyEncryptionKey(ctx, database, legacy, false); err != nil || !r.Recorded {
		t.Fatalf("legacy first boot: %+v %v", r, err)
	}
	ringed := ringService(t, master, true)
	r, err := VerifyEncryptionKey(ctx, database, ringed, false)
	if err != nil || !r.Match || !r.Migrated || r.MigratedFromPrevious {
		t.Fatalf("legacy digest must be accepted and migrated, not as a master change: %+v %v", r, err)
	}
	var stored string
	if err := database.QueryRowContext(ctx, `SELECT value FROM cluster_state WHERE name = ?`, keyCheckName).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != ringed.StableHash("mcharbor-key-check") || stored == ringed.LegacyStableHash("mcharbor-key-check") {
		t.Fatal("the stored digest was not rewritten to the ring digest")
	}
	if r, err := VerifyEncryptionKey(ctx, database, ringed, false); err != nil || !r.Match || r.Migrated {
		t.Fatalf("second boot must match without migrating: %+v %v", r, err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, legacy, false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("the legacy digest must be accepted only once, got %v", err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, other, true), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("a wrong master key must still be refused, got %v", err)
	}
}

// TestKeyCheckWrongMasterRefusedBeforeMigration guards the upgrade boot of a node with the wrong
// master: its legacy digest differs from the stored one, so it is refused and nothing is rewritten.
func TestKeyCheckWrongMasterRefusedBeforeMigration(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	other := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, master, false), false); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, other, true), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("wrong master with a ring must be refused, got %v", err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, master, false), false); err != nil {
		t.Fatalf("the original legacy digest must be untouched, got %v", err)
	}
}

// TestKeyCheckAcceptsPreviousMasterOnce guards a master change made through ENCRYPTION_KEY_PREVIOUS:
// the row written with the old raw master is accepted once from a node that names that old master as
// previous, and rewritten to the current digest; a node without it, or with a wrong previous, is
// refused and leaves the row alone, and afterwards the old master is a stranger.
func TestKeyCheckAcceptsPreviousMasterOnce(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	oldMaster := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	newMaster := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, oldMaster, false), false); err != nil {
		t.Fatal(err)
	}
	readRow := func() string {
		var v string
		if err := database.QueryRowContext(ctx, `SELECT value FROM cluster_state WHERE name = ?`, keyCheckName).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := readRow()

	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, newMaster, true), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("a new master without ENCRYPTION_KEY_PREVIOUS must be refused, got %v", err)
	}
	wrongPrev := ringService(t, newMaster, true)
	if err := wrongPrev.SetPreviousMaster(bytes.Repeat([]byte{8}, 32)); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, wrongPrev, false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("a wrong previous master must be refused, got %v", err)
	}
	if readRow() != before {
		t.Fatal("a refused check rewrote the row")
	}

	changed := ringService(t, newMaster, true)
	if err := changed.SetPreviousMaster(bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	r, err := VerifyEncryptionKey(ctx, database, changed, false)
	if err != nil || !r.Match || !r.Migrated || !r.MigratedFromPrevious {
		t.Fatalf("the previous master's digest must be accepted and migrated, flagged as from the previous key: %+v %v", r, err)
	}
	if readRow() != changed.StableHash(keyCheckValue) {
		t.Fatal("the row was not rewritten to the current digest")
	}
	if r, err := VerifyEncryptionKey(ctx, database, changed, false); err != nil || !r.Match || r.Migrated {
		t.Fatalf("the second boot must match without migrating: %+v %v", r, err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, ringService(t, oldMaster, false), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("the old master must be refused after the migration, got %v", err)
	}
}

type fixedHasher string

func (h fixedHasher) StableHash(v string) string { return string(h) + ":" + v }

// TestKeyCheckCatchesANodeWithItsOwnKey guards the HA failure where a node that
// generated its own key joins a shared database: first boot records, a different key
// is refused, and only an explicit reset accepts it.
func TestKeyCheckCatchesANodeWithItsOwnKey(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if r, err := VerifyEncryptionKey(ctx, database, fixedHasher("A"), false); err != nil || !r.Recorded {
		t.Fatalf("first boot: %+v %v", r, err)
	}
	if r, err := VerifyEncryptionKey(ctx, database, fixedHasher("A"), false); err != nil || !r.Match || r.Recorded {
		t.Fatalf("same key: %+v %v", r, err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, fixedHasher("B"), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("other key accepted: %v", err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, fixedHasher("B"), true); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := VerifyEncryptionKey(ctx, database, fixedHasher("A"), false); !errors.Is(err, ErrEncryptionKeyMismatch) {
		t.Fatalf("after reset the old key must be the stranger: %v", err)
	}
}
