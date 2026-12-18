// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"testing"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
)

// TestContainerEventMapping: the Docker actions that change whether a container serves
// map onto the four statuses; destroy closes; anything else is ignored.
func TestContainerEventMapping(t *testing.T) {
	cases := []struct {
		action, status, detail string
		closes, ok             bool
	}{
		{"start", StatusUp, "running", false, true},
		{"unpause", StatusUp, "running", false, true},
		{"die", StatusDown, "stopped", false, true},
		{"stop", StatusDown, "stopped", false, true},
		{"pause", StatusDown, "paused", false, true},
		{"health_status: unhealthy", StatusDegraded, "unhealthy", false, true},
		{"health_status: healthy", StatusUp, "healthy", false, true},
		{"health_status: starting", StatusUp, "starting", false, true},
		{"destroy", "", "", true, true},
		{"exec_start: sh", "", "", false, false},
	}
	for _, c := range cases {
		status, detail, closes, ok := statusForEvent(c.action)
		if status != c.status || detail != c.detail || closes != c.closes || ok != c.ok {
			t.Errorf("%q -> (%q,%q,%v,%v), want (%q,%q,%v,%v)", c.action, status, detail, closes, ok, c.status, c.detail, c.closes, c.ok)
		}
	}
}

// TestContainerStateMapping: the reconcile reads state and the status string's health.
func TestContainerStateMapping(t *testing.T) {
	cases := []struct{ state, status, want, detail string }{
		{"running", "Up 3 hours", StatusUp, "running"},
		{"running", "Up 3 hours (unhealthy)", StatusDegraded, "unhealthy"},
		{"running", "Up 2 seconds (health: starting)", StatusUp, "starting"},
		{"running", "Up 3 hours (healthy)", StatusUp, "healthy"},
		{"restarting", "Restarting (1) 2 seconds ago", StatusDown, "restarting"},
		{"paused", "Up 1 hour (Paused)", StatusDown, "paused"},
		{"exited", "Exited (137) 1 minute ago", StatusDown, "stopped"},
	}
	for _, c := range cases {
		got, detail := statusForState(c.state, c.status)
		if got != c.want || detail != c.detail {
			t.Errorf("%s/%q -> %s/%s, want %s/%s", c.state, c.status, got, detail, c.want, c.detail)
		}
	}
}

// TestReconcileContainers: one pass opens a span per listed container and closes the span
// of a container that disappeared while nobody watched; a second identical pass writes nothing.
func TestReconcileContainers(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("removed"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	list := []containerObs{
		{ID: "1", Name: "web", Project: "shop", State: "running", Status: "Up 1 hour"},
		{ID: "2", Name: "db", Project: "shop", State: "exited", Status: "Exited (0)"},
	}
	at := t0.Add(time.Hour)
	if err := reconcileContainers(t.Context(), s, "e1", list, at, nil); err != nil {
		t.Fatal(err)
	}
	if err := reconcileContainers(t.Context(), s, "e1", list, at.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, database, "1=1"); n != 3 {
		t.Fatalf("spans = %d, want 3 (removed closed, web up, db down)", n)
	}
	if countRows(t, database, "subject_id = 'removed' AND ended_at IS NULL") != 0 {
		t.Fatal("a vanished container kept its open span")
	}
	if countRows(t, database, "subject_id = 'web' AND group_key = 'shop' AND status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("web has no open up span in its compose project")
	}
}

// TestContainerEventFeed: a published status change lands as a span, and a destroy of
// the same instance closes it.
func TestContainerEventFeed(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	handle := containerEventHandler(s, nil)
	ctx := context.Background()
	handle(ctx, containersc.StatusChanged{EnvironmentID: "e1", ContainerID: "abc", Name: "web", Action: "start", At: t0})
	handle(ctx, containersc.StatusChanged{EnvironmentID: "e1", ContainerID: "abc", Name: "web", Action: "health_status: unhealthy", At: t0.Add(time.Minute)})
	if countRows(t, database, "status = 'degraded' AND ended_at IS NULL") != 1 {
		t.Fatal("unhealthy did not open a degraded span")
	}
	handle(ctx, containersc.StatusChanged{EnvironmentID: "e1", ContainerID: "abc", Name: "web", Action: "destroy", At: t0.Add(2 * time.Minute)})
	if countRows(t, database, "ended_at IS NULL") != 0 {
		t.Fatal("destroy left an open span")
	}
}
