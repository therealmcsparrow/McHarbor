// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"testing"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
)

// TestUptimeReportsUntrackedTime: a 30-day window with three hours of history says so,
// instead of reading as 30 days at 100 %.
func TestUptimeReportsUntrackedTime(t *testing.T) {
	now := t0.Add(30 * 24 * time.Hour)
	from := t0
	start := now.Add(-3 * time.Hour)
	spans := []Span{{Status: StatusUp, Detail: "running", StartedAt: formatTime(start)}}
	u := computeUptime(spans, from, now, now)
	if u.ObservedSeconds != 3*3600 {
		t.Fatalf("observed = %d, want %d", u.ObservedSeconds, 3*3600)
	}
	if want := int64(30*24*3600 - 3*3600); u.UntrackedSeconds != want {
		t.Fatalf("untracked = %d, want %d", u.UntrackedSeconds, want)
	}
	if u.TrackedSince != formatTime(start) {
		t.Fatalf("trackedSince = %q, want %q", u.TrackedSince, formatTime(start))
	}
}

// TestUptimeUnknownIsTrackedNotObserved: an unknown span is time McHarbor knew it could
// not see, so it is neither untracked nor observed.
func TestUptimeUnknownIsTrackedNotObserved(t *testing.T) {
	from, to := t0, t0.Add(4*time.Hour)
	end := formatTime(t0.Add(2 * time.Hour))
	spans := []Span{
		{Status: StatusUnknown, Detail: "monitoring_gap", StartedAt: formatTime(t0.Add(time.Hour)), EndedAt: &end},
		{Status: StatusUp, Detail: "running", StartedAt: end},
	}
	u := computeUptime(spans, from, to, to)
	if u.UntrackedSeconds != 3600 || u.UnknownSeconds != 3600 || u.ObservedSeconds != 2*3600 {
		t.Fatalf("untracked/unknown/observed = %d/%d/%d, want 3600/3600/7200", u.UntrackedSeconds, u.UnknownSeconds, u.ObservedSeconds)
	}
	if u.TrackedSince != formatTime(t0.Add(time.Hour)) {
		t.Fatalf("trackedSince = %q (an unknown span counts as tracked)", u.TrackedSince)
	}
}

func startedAt(at time.Time) startedFunc {
	return func(context.Context, string) (time.Time, bool) { return at, true }
}

// TestReconcileSeedsFromStartedAt: a container first seen running began its span when
// Docker started it, not when the reconcile first listed it.
func TestReconcileSeedsFromStartedAt(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	at := t0.Add(time.Hour)
	list := []containerObs{{ID: "1", Name: "web", State: "running", Status: "Up 4 minutes"}}
	if err := reconcileContainers(t.Context(), s, "e1", list, at, startedAt(at.Add(-4*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "subject_id = 'web' AND status = 'up' AND started_at = ?", formatTime(at.Add(-4*time.Minute))) != 1 {
		t.Fatal("the first span did not start at State.StartedAt")
	}
}

// TestReconcileSeedClaimsNoHealthItDidNotSee: the back-dated stretch is plain running;
// the health the list reports now is recorded from now, never from StartedAt.
func TestReconcileSeedClaimsNoHealthItDidNotSee(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	at := t0.Add(time.Hour)
	start := at.Add(-4 * time.Minute)
	list := []containerObs{{ID: "1", Name: "web", State: "running", Status: "Up 4 minutes (unhealthy)"}}
	if err := reconcileContainers(t.Context(), s, "e1", list, at, startedAt(start)); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "status = 'up' AND detail = 'running' AND started_at = ? AND ended_at = ?", formatTime(start), formatTime(at)) != 1 {
		t.Fatal("the seeded stretch is not plain running from StartedAt to now")
	}
	if countRows(t, database, "status = 'degraded' AND detail = 'unhealthy' AND started_at = ? AND ended_at IS NULL", formatTime(at)) != 1 {
		t.Fatal("the current health was not recorded from now")
	}
}

// TestReconcileSeedNeverRewritesKnownHistory: a start before the subject's last span
// ended is not believed, and a subject with an open known span is left alone.
func TestReconcileSeedNeverRewritesKnownHistory(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Close(t.Context(), "e1", SubjectContainer, "web", "", t0.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Hour)
	list := []containerObs{{ID: "id-web", Name: "web", State: "running", Status: "Up 2 hours"}}
	if err := reconcileContainers(t.Context(), s, "e1", list, at, startedAt(t0.Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "ended_at IS NULL AND started_at = ?", formatTime(at)) != 1 {
		t.Fatal("a start before the last span ended was used")
	}
}

// TestReconcileSeedEndsAnUnknownGapAtStartedAt: a container restarted while it was
// unobservable is up from its start, not from the next tick.
func TestReconcileSeedEndsAnUnknownGapAtStartedAt(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUnknown, "monitoring_gap", t0); err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Hour)
	list := []containerObs{{ID: "id-web", Name: "web", State: "running", Status: "Up 10 minutes"}}
	if err := reconcileContainers(t.Context(), s, "e1", list, at, startedAt(at.Add(-10*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "status = 'up' AND ended_at IS NULL AND started_at = ?", formatTime(at.Add(-10*time.Minute))) != 1 {
		t.Fatal("the unknown gap was not ended at State.StartedAt")
	}
}

// TestReconcileClosesRecreateRenames: the "<id prefix>_name" container compose leaves
// behind during a recreate is not a subject; a stray span it opened is closed.
func TestReconcileClosesRecreateRenames(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	id := "2c68ea1cd3e0aabbccddeeff00112233445566778899aabbccddeeff00112233"
	stray := Subject{EnvironmentID: "e1", Type: SubjectContainer, ID: "2c68ea1cd3e0_web", Name: "2c68ea1cd3e0_web", InstanceID: id}
	if _, err := s.Record(t.Context(), stray, StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	list := []containerObs{
		{ID: id, Name: "2c68ea1cd3e0_web", State: "running", Status: "Up 1 hour"},
		{ID: "new", Name: "web", State: "running", Status: "Up 1 second"},
	}
	if err := reconcileContainers(t.Context(), s, "e1", list, t0.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "subject_id = '2c68ea1cd3e0_web' AND ended_at IS NULL") != 0 {
		t.Fatal("the renamed container kept an open span")
	}
	if countRows(t, database, "subject_id = 'web' AND ended_at IS NULL") != 1 {
		t.Fatal("the recreated container has no open span")
	}
}

// TestContainerEventIgnoresRecreateRenames: the dying container's last health event
// under its temporary name opens no subject.
func TestContainerEventIgnoresRecreateRenames(t *testing.T) {
	database := newTestDB(t)
	handle := containerEventHandler(NewStore(database), nil)
	id := "2c68ea1cd3e0aabbccddeeff00112233445566778899aabbccddeeff00112233"
	handle(t.Context(), containersc.StatusChanged{EnvironmentID: "e1", ContainerID: id, Name: "2c68ea1cd3e0_web", Action: "health_status: healthy", At: t0})
	if n := countRows(t, database, "1=1"); n != 0 {
		t.Fatalf("spans = %d, want 0", n)
	}
}
