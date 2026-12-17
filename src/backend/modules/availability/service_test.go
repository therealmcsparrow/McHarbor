// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"math"
	"testing"
	"time"
)

func span(status string, from, to time.Duration) Span {
	sp := Span{Status: status, StartedAt: formatTime(t0.Add(from))}
	if to >= 0 {
		e := formatTime(t0.Add(to))
		sp.EndedAt = &e
	}
	return sp
}

func near(t *testing.T, what string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 0.01 {
		t.Fatalf("%s = %v, want %.2f", what, got, want)
	}
}

// TestComputeUptimeClampsAndCountsTheOpenSpan: spans are clipped to the window, the open
// span runs to now, and unknown time is left out of both denominators.
func TestComputeUptimeClampsAndCountsTheOpenSpan(t *testing.T) {
	h := time.Hour
	spans := []Span{
		span(StatusUp, -10*h, 2*h),     // clipped to [0,2h): 2h up
		span(StatusDegraded, 2*h, 3*h), // 1h degraded
		span(StatusDown, 3*h, 4*h),     // 1h down
		span(StatusUnknown, 4*h, 6*h),  // 2h unknown, excluded
		span(StatusUp, 6*h, -1),        // open: runs to now = 10h, 4h up
	}
	u := computeUptime(spans, t0, t0.Add(24*h), t0.Add(10*h))
	if u.UpSeconds != int64(6*h/time.Second) || u.DegradedSeconds != 3600 || u.DownSeconds != 3600 || u.UnknownSeconds != 7200 {
		t.Fatalf("seconds = up %d degraded %d down %d unknown %d", u.UpSeconds, u.DegradedSeconds, u.DownSeconds, u.UnknownSeconds)
	}
	near(t, "availability", u.AvailabilityPercent, 7.0/8.0*100)
	near(t, "health", u.HealthPercent, 6.0/8.0*100)
	if u.Transitions != 4 {
		t.Fatalf("transitions = %d, want the 4 changes inside the window", u.Transitions)
	}
}

// TestComputeUptimeWithNoObservedTime has no percentage rather than a fake 0 or 100.
func TestComputeUptimeWithNoObservedTime(t *testing.T) {
	u := computeUptime([]Span{span(StatusUnknown, 0, time.Hour)}, t0, t0.Add(2*time.Hour), t0.Add(2*time.Hour))
	if u.AvailabilityPercent != nil || u.HealthPercent != nil {
		t.Fatal("an all-unknown window reported a percentage")
	}
}

// TestBucketTimelineWorstWins: a bucket with any downtime reads down, unknown outranks up,
// and a bucket before history began stays empty.
func TestBucketTimelineWorstWins(t *testing.T) {
	m := time.Minute
	spans := []Span{
		span(StatusUp, 10*m, 25*m),
		span(StatusDown, 25*m, 26*m),
		span(StatusUp, 26*m, 40*m),
		span(StatusUnknown, 40*m, 45*m),
		span(StatusUp, 45*m, -1),
	}
	b := bucketTimeline(spans, t0, t0.Add(60*m), t0.Add(60*m), 6)
	want := []string{"", StatusUp, StatusDown, StatusUp, StatusUnknown, StatusUp}
	for i, w := range want {
		if b[i].Status != w {
			t.Fatalf("bucket %d = %q, want %q (all: %+v)", i, b[i].Status, w, b)
		}
	}
}

// TestUptimeWindowsReadTheStore: the service's 24h figure over a real table, with the
// open span counted up to now.
func TestUptimeWindowsReadTheStore(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database)
	now := t0.Add(48 * time.Hour)
	svc.now = func() time.Time { return now }
	if _, err := svc.store.Record(t.Context(), ctr("web"), StatusUp, "running", now.Add(-30*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.store.Record(t.Context(), ctr("web"), StatusDown, "stopped", now.Add(-6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	u, err := svc.Uptime(t.Context(), "e1", SubjectContainer, "web", now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "24h availability", u.AvailabilityPercent, 75)
	if u.FirstSeen != formatTime(now.Add(-30*time.Hour)) {
		t.Fatalf("firstSeen = %s", u.FirstSeen)
	}
	rows, total, err := svc.Subjects(t.Context(), "e1", []string{SubjectContainer}, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || rows[0].Status != StatusDown {
		t.Fatalf("subjects = %d %+v", total, rows)
	}
	near(t, "subjects 24h", rows[0].Uptime24h, 75)
	near(t, "subjects 7d", rows[0].Uptime7d, 24.0/30.0*100)
	if _, hidden, err := svc.Subjects(t.Context(), "e1", []string{"other_pod"}, 1, 25); err != nil || hidden != 0 {
		t.Fatalf("a type outside the allowed set listed %d subjects (err %v)", hidden, err)
	}
	if _, other, err := svc.Subjects(t.Context(), "e2", []string{SubjectContainer}, 1, 25); err != nil || other != 0 {
		t.Fatalf("another environment sees %d subjects (err %v)", other, err)
	}
}
