// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"errors"
	"testing"
	"time"
)

// TestRetentionDays: 90 until an operator sets it, a stored value is held to 7..730, and
// the writer refuses anything outside those bounds rather than storing it.
func TestRetentionDays(t *testing.T) {
	database := newTestDB(t)
	ctx := t.Context()
	if got := ReadRetentionDays(ctx, database); got != DefaultRetentionDays {
		t.Fatalf("unset retention = %d, want %d", got, DefaultRetentionDays)
	}
	for _, bad := range []int{0, 6, 731} {
		if err := WriteRetentionDays(ctx, database, bad); !errors.Is(err, ErrRetentionOutOfRange) {
			t.Fatalf("WriteRetentionDays(%d) = %v, want ErrRetentionOutOfRange", bad, err)
		}
	}
	if err := WriteRetentionDays(ctx, database, 30); err != nil {
		t.Fatal(err)
	}
	if err := WriteRetentionDays(ctx, database, 31); err != nil {
		t.Fatal(err)
	}
	if got := ReadRetentionDays(ctx, database); got != 31 {
		t.Fatalf("retention = %d, want 31", got)
	}
	if _, err := database.Exec(`UPDATE settings SET value = '5000' WHERE key = ?`, RetentionKey); err != nil {
		t.Fatal(err)
	}
	if got := ReadRetentionDays(ctx, database); got != MaxRetentionDays {
		t.Fatalf("a hand-written 5000 read as %d, want the %d ceiling", got, MaxRetentionDays)
	}
}

// TestHeartbeatRoundTrip: the gap check reads back exactly what the tick wrote.
func TestHeartbeatRoundTrip(t *testing.T) {
	database := newTestDB(t)
	if _, ok := readHeartbeat(t.Context(), database); ok {
		t.Fatal("a fresh install has a heartbeat")
	}
	for _, at := range []time.Time{t0, t0.Add(time.Minute)} {
		if err := writeHeartbeat(t.Context(), database, at); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := readHeartbeat(t.Context(), database)
	if !ok || !got.Equal(t0.Add(time.Minute)) {
		t.Fatalf("heartbeat = %v %v", got, ok)
	}
}

// TestRepairOnStartOnlyAfterAGap: a restart inside two ticks changes nothing; a longer
// absence turns the open span unknown from the heartbeat.
func TestRepairOnStartOnlyAfterAGap(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database)
	if _, err := svc.store.Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	if err := writeHeartbeat(t.Context(), database, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return t0.Add(time.Hour + 90*time.Second) }
	RepairOnStart(t.Context(), svc, discardLogger())
	if countRows(t, database, "status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("a short restart was treated as a gap")
	}
	svc.now = func() time.Time { return t0.Add(3 * time.Hour) }
	RepairOnStart(t.Context(), svc, discardLogger())
	if countRows(t, database, "status = 'unknown' AND ended_at IS NULL") != 1 {
		t.Fatal("a two-hour absence did not open an unknown span")
	}
}
