// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// twoNodes boots node A and node B on one database and returns both services and A's store DB.
func twoNodes(t *testing.T) (a, b *encryption.Service, bReloader *Reloader, rotateA func() string) {
	t.Helper()
	database, path := migratedDB(t)
	a, b = newEnc(t, masterA), newEnc(t, masterA)
	if err := bootNode(context.Background(), NewStore(database), a, (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	bDB := openDB(t, path)
	if err := bootNode(context.Background(), NewStore(bDB), b, (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	aReloader := NewReloader(NewStore(database), a, quiet())
	rotateA = func() string {
		kid := rotate(t, database, a)
		if err := aReloader.Reload(context.Background()); err != nil {
			t.Fatal(err)
		}
		return kid
	}
	return a, b, NewReloader(NewStore(bDB), b, quiet()), rotateA
}

// TestReloadPicksUpNewKid guards the periodic sync: after another node rotates, one Reload makes
// the new kid known and active here while the retiring kid stays readable.
func TestReloadPicksUpNewKid(t *testing.T) {
	a, b, r, rotateA := twoNodes(t)
	oldKid := b.ActiveKid()
	oldValue, err := a.Encrypt("old")
	if err != nil {
		t.Fatal(err)
	}
	newKid := rotateA()
	if b.KnowsKid(newKid) {
		t.Fatal("B knows the new kid before reloading")
	}
	if err := r.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !b.KnowsKid(newKid) || b.ActiveKid() != newKid || !b.KnowsKid(oldKid) {
		t.Fatalf("after Reload active=%q, knows new=%v old=%v", b.ActiveKid(), b.KnowsKid(newKid), b.KnowsKid(oldKid))
	}
	if got, err := b.Decrypt(oldValue); err != nil || got != "old" {
		t.Fatalf("retiring kid value = %q, %v", got, err)
	}
}

// TestUnknownKidTriggersReload guards the on-demand sync: Decrypt of a value under a kid this node
// has not loaded reloads once and opens it, and triggered reloads are limited to one per second.
func TestUnknownKidTriggersReload(t *testing.T) {
	a, b, r, rotateA := twoNodes(t)
	clock := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return clock }
	var waited []time.Duration
	r.sleep = func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		clock = clock.Add(d)
		return nil
	}
	b.SetReloader(r.Trigger)

	rotateA()
	sealed, err := a.Encrypt("after rotation")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := b.Decrypt(sealed); err != nil || got != "after rotation" {
		t.Fatalf("Decrypt with an unknown kid = %q, %v", got, err)
	}
	if r.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", r.reloads)
	}

	rotateA()
	second, err := a.Encrypt("second rotation")
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(300 * time.Millisecond)
	if got, err := b.Decrypt(second); err != nil || got != "second rotation" || r.reloads != 2 {
		t.Fatalf("a second rotation within a second must decrypt on first try: %q, %v (reloads %d)", got, err, r.reloads)
	}
	if len(waited) != 1 || waited[0] != 700*time.Millisecond {
		t.Fatalf("the trigger must wait out the rest of the second, waited %v", waited)
	}
}

// TestTriggerCoalescesBehindAReload guards a burst of unknown kids: a trigger that queued behind a
// reload finished after it started does not reload again, so a burst costs one read, not one each.
func TestTriggerCoalescesBehindAReload(t *testing.T) {
	_, _, r, _ := twoNodes(t)
	var mu sync.Mutex
	clock := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	asked := make(chan struct{}, 4)
	r.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		select {
		case asked <- struct{}{}:
		default:
		}
		return clock
	}
	r.sleep = func(context.Context, time.Duration) error {
		t.Error("a coalesced trigger must not wait")
		return nil
	}
	advance := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(d)
	}

	r.mu.Lock()
	for len(asked) > 0 {
		<-asked
	}
	advance(2 * time.Second)
	done := make(chan error, 1)
	go func() { done <- r.Trigger(context.Background()) }()
	<-asked
	advance(time.Second)
	if err := r.reloadLocked(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.mu.Unlock()
	if err := <-done; err != nil || r.reloads != 1 {
		t.Fatalf("queued trigger: err=%v reloads=%d, want the one reload it queued behind", err, r.reloads)
	}
}

// TestTriggerBoundedByTimeout guards a Decrypt waiting on the window: a cancelled wait returns its
// error instead of hanging, and no reload happens.
func TestTriggerBoundedByTimeout(t *testing.T) {
	_, _, r, _ := twoNodes(t)
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.Trigger(ctx); !errors.Is(err, context.Canceled) || r.reloads != 1 {
		t.Fatalf("cancelled trigger: err=%v reloads=%d", err, r.reloads)
	}
}

// TestReloaderTicks guards the background job: once started it reloads on its interval and Stop
// ends the goroutine.
func TestReloaderTicks(t *testing.T) {
	_, b, r, rotateA := twoNodes(t)
	r.interval = 10 * time.Millisecond
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	newKid := rotateA()
	deadline := time.Now().Add(5 * time.Second)
	for !b.KnowsKid(newKid) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if err := r.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !b.KnowsKid(newKid) {
		t.Fatal("the ticker never reloaded the ring")
	}
	if err := r.Stop(context.Background()); err != nil {
		t.Fatalf("a second Stop must be harmless: %v", err)
	}
}
