// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestLoadRingAfterMissLogsAFailedRead: a ring read that fails is logged (the lookup still fails
// closed), so a node that keeps refusing tokens says why.
func TestLoadRingAfterMissLogsAFailedRead(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	svc := newTestService(t, 42)
	svc.SetReloader(func(context.Context) error { return errors.New("database is locked") })
	if svc.LoadRingAfterMiss(context.Background()) {
		t.Fatal("a failed read reported a ring")
	}
	if !strings.Contains(buf.String(), "database is locked") {
		t.Fatalf("the failed ring read was not logged: %q", buf.String())
	}
}

// TestLoadRingAfterMiss: a node still without a ring (pending_switch) that misses a fingerprint asks
// for the ring once; it reports true only when a ring is now loaded, never waits, and asks at most
// once per gap however many lookups miss. A node that has a ring never asks.
func TestLoadRingAfterMiss(t *testing.T) {
	svc := newTestService(t, 41)
	if svc.LoadRingAfterMiss(context.Background()) {
		t.Fatal("no reloader installed, yet a ring was reported")
	}
	data, mac, _ := testRing(t, svc)
	calls := 0
	stored := false
	svc.SetReloader(func(context.Context) error {
		calls++
		if stored {
			return svc.LoadRing([]WrappedKey{data, mac})
		}
		return nil
	})
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	svc.missClock = func() time.Time { return now }

	if svc.LoadRingAfterMiss(context.Background()) || calls != 1 {
		t.Fatalf("with no stored ring: calls=%d", calls)
	}
	for range 5 {
		if svc.LoadRingAfterMiss(context.Background()) {
			t.Fatal("a ring was reported inside the gap")
		}
	}
	if calls != 1 {
		t.Fatalf("a burst of misses read the ring %d times, want 1", calls)
	}
	stored = true
	now = now.Add(missReloadGap)
	if !svc.LoadRingAfterMiss(context.Background()) || calls != 2 {
		t.Fatalf("after another node switched: calls=%d active=%q", calls, svc.ActiveKid())
	}
	now = now.Add(missReloadGap)
	if svc.LoadRingAfterMiss(context.Background()) || calls != 2 {
		t.Fatalf("a node with a ring asked again: calls=%d", calls)
	}
}
