// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

var masterA = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	database, err := db.Open(db.Config{Driver: db.DriverSQLite, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	return database
}

func migratedDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "k.db")
	database := openDB(t, path)
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database, path
}

func newEnc(t *testing.T, master string) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

type countingCheck struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (c *countingCheck) check(context.Context, bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.err
}

// bootNode boots one node's ring the way the platform does.
func bootNode(ctx context.Context, store *Store, enc *encryption.Service, check func(context.Context, bool) error) error {
	return NewReloader(store, enc, quiet()).Boot(ctx, check)
}

func activeCount(t *testing.T, database *sql.DB, kind encryption.KeyKind) int {
	t.Helper()
	var n int
	if err := database.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM encryption_keys WHERE kind = ? AND state = 'active'`, string(kind)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func rowCount(t *testing.T, database *sql.DB) int {
	t.Helper()
	var n int
	if err := database.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM encryption_keys`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// rotate stands in for the Task 10 rotate path: a new active data key, the old one retiring.
func rotate(t *testing.T, database *sql.DB, enc *encryption.Service) string {
	t.Helper()
	kid, wrapped, raw, err := enc.WrapNewKey(encryption.KindData)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.ExecContext(ctx, `UPDATE encryption_keys SET state = 'retiring', active_slot = kid, updated_at = ? WHERE kind = 'data' AND state = 'active'`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO encryption_keys (id, kid, kind, wrapped, state, active_slot, created_at, updated_at, activated_at) VALUES (?, ?, 'data', ?, 'active', 'data', ?, ?, ?)`,
		xid.New().String(), kid, wrapped, now, now, now); err != nil {
		t.Fatal(err)
	}
	return kid
}

// TestBootCreatesOneActivePerKind guards the first boot: one active data key and one active hmac
// key are stored and loaded, new values are v2 under that data key, and the key check runs before
// the ring is created and again after it, so its digest can move to the ring key.
func TestBootCreatesOneActivePerKind(t *testing.T) {
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	c := &countingCheck{}
	if err := bootNode(context.Background(), NewStore(database), enc, c.check); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	if rowCount(t, database) != 2 || activeCount(t, database, encryption.KindData) != 1 || activeCount(t, database, encryption.KindHMAC) != 1 {
		t.Fatalf("want exactly one active key per kind, have %d rows", rowCount(t, database))
	}
	if c.calls != 2 {
		t.Fatalf("key check ran %d times on first boot, want 2 (verify, then migrate)", c.calls)
	}
	sealed, err := enc.Encrypt("x")
	if err != nil {
		t.Fatal(err)
	}
	if kid, format := encryption.KidOf(sealed); format != "v2" || kid != enc.ActiveKid() || kid == "" {
		t.Fatalf("value sealed as %s under %q, active %q", format, kid, enc.ActiveKid())
	}
	var stored string
	if err := database.QueryRowContext(context.Background(), `SELECT wrapped FROM encryption_keys WHERE kid = ?`, enc.ActiveKid()).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || encryption.IsEncrypted(stored) {
		t.Fatalf("wrapped key stored in an unexpected shape")
	}
}

// TestBootIsIdempotent guards every later boot: the stored ring is loaded as is, nothing new is
// created, and the key check runs once.
func TestBootIsIdempotent(t *testing.T) {
	database, _ := migratedDB(t)
	first := newEnc(t, masterA)
	if err := bootNode(context.Background(), NewStore(database), first, (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	sealed, err := first.Encrypt("kept")
	if err != nil {
		t.Fatal(err)
	}
	second := newEnc(t, masterA)
	c := &countingCheck{}
	if err := bootNode(context.Background(), NewStore(database), second, c.check); err != nil {
		t.Fatalf("second Boot: %v", err)
	}
	if rowCount(t, database) != 2 || second.ActiveKid() != first.ActiveKid() || c.calls != 1 {
		t.Fatalf("second boot changed the ring: rows %d, kids %q/%q, checks %d", rowCount(t, database), first.ActiveKid(), second.ActiveKid(), c.calls)
	}
	if got, err := second.Decrypt(sealed); err != nil || got != "kept" {
		t.Fatalf("Decrypt after reboot = %q, %v", got, err)
	}
}

// TestTwoNodesBootConcurrentlyOneWins guards two nodes starting together on one database: the
// unique active-per-kind index lets one insert win, and the loser adopts the winner's ring.
func TestTwoNodesBootConcurrentlyOneWins(t *testing.T) {
	for round := range 5 {
		_, path := migratedDB(t)
		dbs := []*sql.DB{openDB(t, path), openDB(t, path)}
		encs := []*encryption.Service{newEnc(t, masterA), newEnc(t, masterA)}
		errs := make([]error, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = bootNode(context.Background(), NewStore(dbs[i]), encs[i], (&countingCheck{}).check)
			}()
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d: node %d Boot: %v", round, i, err)
			}
		}
		if rowCount(t, dbs[0]) != 2 || activeCount(t, dbs[0], encryption.KindData) != 1 || activeCount(t, dbs[0], encryption.KindHMAC) != 1 {
			t.Fatalf("round %d: %d rows after a concurrent boot, want one active per kind", round, rowCount(t, dbs[0]))
		}
		if encs[0].ActiveKid() == "" || encs[0].ActiveKid() != encs[1].ActiveKid() {
			t.Fatalf("round %d: nodes disagree on the active kid: %q vs %q", round, encs[0].ActiveKid(), encs[1].ActiveKid())
		}
		if encs[0].StableHash("v") != encs[1].StableHash("v") {
			t.Fatalf("round %d: nodes disagree on the hmac key", round)
		}
		sealed, err := encs[0].Encrypt("shared")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := encs[1].Decrypt(sealed); err != nil || got != "shared" {
			t.Fatalf("round %d: cross-node Decrypt = %q, %v", round, got, err)
		}
	}
}

// TestOneActivePerKindIsAPlainUniqueKey guards the portable rule behind the concurrent boot: no
// partial index (MySQL skips those), and a second active key of a kind is refused by a plain UNIQUE
// key while a retiring one of the same kind is accepted.
func TestOneActivePerKindIsAPlainUniqueKey(t *testing.T) {
	database, _ := migratedDB(t)
	ctx := context.Background()
	var partial int
	if err := database.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND tbl_name = 'encryption_keys' AND sql LIKE '% WHERE %'`).Scan(&partial); err != nil {
		t.Fatal(err)
	}
	if partial != 0 {
		t.Fatalf("encryption_keys has %d partial index(es); the active rule must not depend on them", partial)
	}
	enc := newEnc(t, masterA)
	store := NewStore(database)
	first, err := newRing(enc)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InsertKeys(ctx, first); err != nil {
		t.Fatal(err)
	}
	second, err := newRing(enc)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InsertKeys(ctx, second[:1]); err == nil {
		t.Fatal("a second active data key was stored")
	}
	second[0].State = encryption.StateRetiring
	if err := store.InsertKeys(ctx, second[:1]); err != nil {
		t.Fatalf("a retiring data key beside the active one was refused: %v", err)
	}
	if activeCount(t, database, encryption.KindData) != 1 || rowCount(t, database) != 3 {
		t.Fatalf("rows %d, active data %d", rowCount(t, database), activeCount(t, database, encryption.KindData))
	}
}

// TestBootSkipsCreationWhenKeyCheckFails guards the wrong-master upgrade boot: the ring is never
// created under a master the key check refused, so fixing the key later still works.
func TestBootSkipsCreationWhenKeyCheckFails(t *testing.T) {
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	refused := errors.New("key mismatch")
	err := bootNode(context.Background(), NewStore(database), enc, (&countingCheck{err: refused}).check)
	if !errors.Is(err, refused) || errors.Is(err, ErrKeyRing) {
		t.Fatalf("Boot = %v, want the key check's own error", err)
	}
	if rowCount(t, database) != 0 || enc.ActiveKid() != "" {
		t.Fatal("a ring was created although the key check failed")
	}
}

// TestBootRefusesRingOfAnotherMaster guards a node with the wrong master against a database that
// already has a ring: the ring cannot be unwrapped, boot fails with ErrKeyRing, and the key check
// never runs (it would hash with the raw master and could rewrite nothing useful).
func TestBootRefusesRingOfAnotherMaster(t *testing.T) {
	database, _ := migratedDB(t)
	if err := bootNode(context.Background(), NewStore(database), newEnc(t, masterA), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	other := newEnc(t, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{4}, 32)))
	c := &countingCheck{}
	err := bootNode(context.Background(), NewStore(database), other, c.check)
	if !errors.Is(err, ErrKeyRing) || c.calls != 0 || other.ActiveKid() != "" {
		t.Fatalf("Boot with another master = %v (checks %d, kid %q), want ErrKeyRing", err, c.calls, other.ActiveKid())
	}
	if rowCount(t, database) != 2 {
		t.Fatal("a refused boot changed the ring rows")
	}
}
