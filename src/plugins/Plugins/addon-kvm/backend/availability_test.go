// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type availLogger struct{}

func (availLogger) Info(string, ...any)  {}
func (availLogger) Warn(string, ...any)  {}
func (availLogger) Error(string, ...any) {}
func (availLogger) Debug(string, ...any) {}

type recordedAvail struct{ env, typ, id, name, status, detail string }

type fakeAvailRecorder struct {
	active     bool
	recordErr  error
	records    []recordedAvail
	reconciled map[string][]string
	scopes     int
}

func (r *fakeAvailRecorder) AvailabilityActive() bool { return r.active }
func (r *fakeAvailRecorder) RecordAvailability(_ context.Context, env, typ, id, name, _, status, detail string, _ time.Time) error {
	if r.recordErr != nil {
		return r.recordErr
	}
	r.records = append(r.records, recordedAvail{env, typ, id, name, status, detail})
	return nil
}
func (r *fakeAvailRecorder) ReconcileAvailability(_ context.Context, env, _, _ string, present []string, _ time.Time) error {
	if r.reconciled == nil {
		r.reconciled = map[string][]string{}
	}
	r.reconciled[env] = present
	return nil
}
func (r *fakeAvailRecorder) MarkAvailabilityUnknown(context.Context, string, string, string, string, time.Time) error {
	return nil
}
func (r *fakeAvailRecorder) ReconcileAvailabilityScopes(context.Context, string, map[string][]string, time.Time) error {
	r.scopes++
	return nil
}

// Record makes the fake a plugin.LifecycleHandle too, as the host's adapter is.
func (r *fakeAvailRecorder) Record(context.Context, plugin.LifecycleEvent) error { return nil }

type bareLifecycle struct{}

func (bareLifecycle) Record(context.Context, plugin.LifecycleEvent) error { return nil }

func availFeed(rec availabilityRecorder, vms *[]VM) (*availabilityFeed, *time.Time) {
	clock := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	f := newAvailabilityFeed(rec, func(context.Context) ([]VM, error) { return *vms, nil }, availLogger{})
	f.now = func() time.Time { return clock }
	return f, &clock
}

func TestVMAvailabilityMapsStateToStatus(t *testing.T) {
	cases := []struct {
		state, status string
		skip          bool
	}{
		{StateRunning, "up", false},
		{StatePaused, "degraded", false},
		{StateStopping, "degraded", false},
		{StateMigrating, "degraded", false},
		{StateStopped, "down", false},
		{StateDefined, "down", false},
		{StateCrashed, "down", false},
		{StateDeleting, "", true},
		{StateUnknown, "unknown", false},
		{"something-new", "unknown", false},
	}
	for _, c := range cases {
		status, _, skip := vmAvailability(c.state)
		if status != c.status || skip != c.skip {
			t.Errorf("state %q: got (%q, skip %v), want (%q, skip %v)", c.state, status, skip, c.status, c.skip)
		}
	}
}

func TestAvailabilityFeedReportsATransitionOnce(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	vms := []VM{{ID: "a", EnvironmentID: "env1", Name: "web", State: StateRunning}}
	f, _ := availFeed(rec, &vms)

	f.tick(context.Background())
	f.tick(context.Background())
	if len(rec.records) != 1 {
		t.Fatalf("an unchanged guest must be reported once, got %d reports", len(rec.records))
	}
	got := rec.records[0]
	if got.typ != "vm" || got.id != "vm/a" || got.status != "up" || got.env != "env1" {
		t.Fatalf("unexpected report %+v", got)
	}

	vms[0].State = StateStopped
	f.tick(context.Background())
	if len(rec.records) != 2 || rec.records[1].status != "down" {
		t.Fatalf("a state change must be reported once more as down, got %+v", rec.records)
	}
}

func TestAvailabilityFeedSkipsWhenNotLeaderAndRereportsOnTakeover(t *testing.T) {
	rec := &fakeAvailRecorder{active: false}
	vms := []VM{{ID: "a", EnvironmentID: "env1", Name: "web", State: StateRunning}}
	f, _ := availFeed(rec, &vms)

	f.tick(context.Background())
	if len(rec.records) != 0 {
		t.Fatalf("a node that is not the recording leader must not report, got %d", len(rec.records))
	}
	rec.active = true
	f.tick(context.Background())
	if len(rec.records) != 1 {
		t.Fatalf("a new leader must report what it sees, got %d", len(rec.records))
	}
}

func TestAvailabilityFeedRetriesAfterAFailedReport(t *testing.T) {
	rec := &fakeAvailRecorder{active: true, recordErr: errors.New("boom")}
	vms := []VM{{ID: "a", EnvironmentID: "env1", Name: "web", State: StateRunning}}
	f, _ := availFeed(rec, &vms)

	f.tick(context.Background())
	rec.recordErr = nil
	f.tick(context.Background())
	if len(rec.records) != 1 {
		t.Fatalf("a report that failed must be sent again, got %d", len(rec.records))
	}
}

func TestAvailabilityFeedClosesVanishedGuestsOnRefreshPass(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	vms := []VM{
		{ID: "a", EnvironmentID: "env1", Name: "web", State: StateRunning},
		{ID: "b", EnvironmentID: "env1", Name: "db", State: StateRunning},
	}
	f, clock := availFeed(rec, &vms)
	f.tick(context.Background())

	vms = vms[:1]
	*clock = clock.Add(availabilityRefresh)
	f.tick(context.Background())
	if got := rec.reconciled["env1"]; len(got) != 1 || got[0] != "vm/a" {
		t.Fatalf("the refresh pass must reconcile to the guests that remain, got %v", got)
	}
	if rec.scopes != 2 {
		t.Fatalf("each full pass reconciles the host scopes, got %d calls", rec.scopes)
	}
}

func TestAvailabilityFeedIgnoresDeletingGuestsAndNilRecorder(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	vms := []VM{{ID: "a", EnvironmentID: "env1", Name: "web", State: StateDeleting}}
	f, _ := availFeed(rec, &vms)
	f.tick(context.Background())
	if len(rec.records) != 0 {
		t.Fatalf("a guest being deleted is not a serving subject, got %d reports", len(rec.records))
	}

	var none *availabilityFeed
	none.tick(context.Background())
	newAvailabilityFeed(nil, nil, availLogger{}).tick(context.Background())
}

func TestAvailabilityRecorderOfIsNilSafe(t *testing.T) {
	if _, ok := availabilityRecorderOf(nil); ok {
		t.Fatal("no Lifecycle handle must yield no recorder")
	}
	if _, ok := availabilityRecorderOf(bareLifecycle{}); ok {
		t.Fatal("a host without the recorder methods must yield no recorder")
	}
	if _, ok := availabilityRecorderOf(&fakeAvailRecorder{}); !ok {
		t.Fatal("a handle with the recorder methods must be found")
	}
}
