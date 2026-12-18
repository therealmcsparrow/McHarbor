// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// TestSeedGateRetriesUntilTheSeedIsDone: a seed another node claimed a moment ago (or one that
// crashed holding the claim) is skipped, the gate stays incomplete so resolution does not yet
// insist on recorded references, and the background retry runs it once the claim goes stale.
// A failed seed is retried too.
func TestSeedGateRetriesUntilTheSeedIsDone(t *testing.T) {
	first, maxWait := seedRetryFirst, seedRetryMax
	seedRetryFirst, seedRetryMax = 10*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { seedRetryFirst, seedRetryMax = first, maxWait })

	_, database := newTestService(t, canUse())
	if _, err := database.Exec(`CREATE TABLE test_seed (id TEXT PRIMARY KEY, claimed_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.Exec(`INSERT INTO test_seed (id, claimed_at, created_at, updated_at) VALUES ('pending', ?, ?, ?)`, now, now, now); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var runs atomic.Int32
	seed := func(context.Context) error {
		if runs.Add(1) == 1 {
			return errors.New("first try fails")
		}
		return nil
	}
	gate := NewSeedGate(database, "test_seed")
	var stuck atomic.Int32
	gate.Run(ctx, seed, func(context.Context, int) { stuck.Add(1) })
	if gate.Complete(ctx) || runs.Load() != 0 {
		t.Fatalf("a freshly claimed seed ran or counted as complete (runs %d)", runs.Load())
	}

	// The claim goes stale, as after a crash: the retry takes it, fails once, then finishes.
	stale := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if _, err := database.Exec(`UPDATE test_seed SET claimed_at = ?`, stale); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !gate.Complete(ctx) {
		if time.Now().After(deadline) {
			t.Fatalf("the seed never completed (runs %d)", runs.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if runs.Load() != 2 {
		t.Fatalf("runs = %d, want a failed try and a successful one", runs.Load())
	}
	if NewSeedGate(nil, "x") != nil || !(*SeedGate)(nil).Complete(ctx) {
		t.Fatal("a gate without a database must count as complete")
	}
}

func newMarkerTable(t *testing.T, createdAt string) (*SeedGate, *Service) {
	t.Helper()
	svc, database := newTestService(t, canUse())
	if _, err := database.Exec(`CREATE TABLE test_seed (id TEXT PRIMARY KEY, claimed_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO test_seed (id, claimed_at, created_at, updated_at) VALUES ('pending', ?, ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), createdAt, createdAt); err != nil {
		t.Fatal(err)
	}
	return NewSeedGate(database, "test_seed"), svc
}

// TestSeedGateEnforcesResourcesSavedAfterTheUpgrade: while the seed is incomplete, a resource saved
// after the marker was written is enforced anyway; one saved before is not, until the seed is done.
// The marker's CURRENT_TIMESTAMP form and Go's RFC3339 are both read.
func TestSeedGateEnforcesResourcesSavedAfterTheUpgrade(t *testing.T) {
	gate, _ := newMarkerTable(t, "2026-12-18 12:00:00")
	ctx := context.Background()
	if gate.Enforce(ctx, "2026-12-18T11:59:59Z") {
		t.Fatal("a resource saved before the upgrade was enforced while the seed is pending")
	}
	if !gate.Enforce(ctx, "2026-12-18T12:00:01Z") {
		t.Fatal("a resource saved after the upgrade was not enforced while the seed is pending")
	}
	if !gate.Enforce(ctx, "2026-12-18 12:30:00.123456+00") {
		t.Fatal("a Postgres-form timestamp after the upgrade was not enforced")
	}
	if _, err := gate.db.Exec(`DELETE FROM test_seed`); err != nil {
		t.Fatal(err)
	}
	if !gate.Enforce(ctx, "2020-01-01T00:00:00Z") {
		t.Fatal("once the seed is complete every resource must be enforced")
	}
}

// TestSeedGateReportsAStuckSeedOnce: a seed that keeps failing is reported once after
// seedStuckAfter tries, and keeps being retried.
func TestSeedGateReportsAStuckSeedOnce(t *testing.T) {
	first, maxWait := seedRetryFirst, seedRetryMax
	seedRetryFirst, seedRetryMax = time.Millisecond, 2*time.Millisecond
	t.Cleanup(func() { seedRetryFirst, seedRetryMax = first, maxWait })
	gate, _ := newMarkerTable(t, "2026-12-18 12:00:00")
	if _, err := gate.db.Exec(`UPDATE test_seed SET claimed_at = NULL`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var tries, stuck atomic.Int32
	gate.Run(ctx, func(context.Context) error { tries.Add(1); return errors.New("always fails") }, func(context.Context, int) { stuck.Add(1) })
	deadline := time.Now().Add(5 * time.Second)
	for tries.Load() < seedStuckAfter+3 {
		if time.Now().After(deadline) {
			t.Fatalf("only %d tries", tries.Load())
		}
		time.Sleep(time.Millisecond)
	}
	if stuck.Load() != 1 {
		t.Fatalf("stuck reported %d times, want once", stuck.Load())
	}
}

// TestRecordExistingOnlyCreatesNoLink: while a seed is open, a resolve refreshes a recorded row
// but never turns an unchecked reference into a link.
func TestRecordExistingOnlyCreatesNoLink(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	ctx := context.Background()
	open := ResolveScope{ResourceType: "stack", ResourceID: "stk1", RecordExistingOnly: true}
	if _, err := svc.ResolveValue(ctx, "${secret:DB}", open, "NEW"); err != nil {
		t.Fatal(err)
	}
	if got := stackLinks(ctx, t, svc); len(got) != 0 {
		t.Fatalf("an open-seed resolve created links: %v", got)
	}
	seedReference(t, svc, db.ID, "stack", "stk1", "web", "KNOWN", 0)
	if _, err := svc.ResolveValue(ctx, "${secret:DB}", open, "KNOWN"); err != nil {
		t.Fatal(err)
	}
	refs, err := svc.References(ctx, db.ID)
	if err != nil || len(refs) != 1 || refs[0].AppliedVersion != db.Version {
		t.Fatalf("the recorded row was not refreshed: %+v, %v", refs, err)
	}
}
