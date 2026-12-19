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
	scopes     map[string]int
}

func (r *fakeAvailRecorder) AvailabilityActive() bool { return r.active }
func (r *fakeAvailRecorder) RecordAvailability(_ context.Context, env, typ, id, name, _, status, detail string, _ time.Time) error {
	if r.recordErr != nil {
		return r.recordErr
	}
	r.records = append(r.records, recordedAvail{env, typ, id, name, status, detail})
	return nil
}
func (r *fakeAvailRecorder) ReconcileAvailability(_ context.Context, env, typ, _ string, present []string, _ time.Time) error {
	if r.reconciled == nil {
		r.reconciled = map[string][]string{}
	}
	r.reconciled[typ+"|"+env] = present
	return nil
}
func (r *fakeAvailRecorder) MarkAvailabilityUnknown(context.Context, string, string, string, string, time.Time) error {
	return nil
}
func (r *fakeAvailRecorder) ReconcileAvailabilityScopes(_ context.Context, typ string, _ map[string][]string, _ time.Time) error {
	if r.scopes == nil {
		r.scopes = map[string]int{}
	}
	r.scopes[typ]++
	return nil
}

// Record makes the fake a plugin.LifecycleHandle too, as the host's adapter is.
func (r *fakeAvailRecorder) Record(context.Context, plugin.LifecycleEvent) error { return nil }

type bareLifecycle struct{}

func (bareLifecycle) Record(context.Context, plugin.LifecycleEvent) error { return nil }

func availFeed(rec availabilityRecorder, subs *[]availabilitySubject) (*availabilityFeed, *time.Time) {
	clock := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	f := newAvailabilityFeed(rec, func(context.Context) ([]availabilitySubject, error) { return *subs, nil }, availLogger{})
	f.now = func() time.Time { return clock }
	return f, &clock
}

func pool(id, state string) availabilitySubject {
	return availabilitySubject{Type: poolSubjectType, Scope: poolScope, ID: id, EnvironmentID: "env1", Name: "pool-" + id, State: state}
}

func TestObjectAvailabilityMapsStateToStatus(t *testing.T) {
	cases := []struct{ state, status string }{
		{StateReady, "up"},
		{StateError, "down"},
		{StateUnknown, "unknown"},
		{"something-new", "unknown"},
	}
	for _, c := range cases {
		if status, _ := objectAvailability(c.state); status != c.status {
			t.Errorf("state %q: got %q, want %q", c.state, status, c.status)
		}
	}
}

func TestAvailabilityFeedReportsATransitionOnce(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	subs := []availabilitySubject{pool("a", StateReady)}
	f, _ := availFeed(rec, &subs)

	f.tick(context.Background())
	f.tick(context.Background())
	if len(rec.records) != 1 {
		t.Fatalf("an unchanged pool must be reported once, got %d reports", len(rec.records))
	}
	got := rec.records[0]
	if got.typ != "compute_pool" || got.id != "pool/a" || got.status != "up" || got.env != "env1" {
		t.Fatalf("unexpected report %+v", got)
	}

	subs[0].State = StateError
	f.tick(context.Background())
	if len(rec.records) != 2 || rec.records[1].status != "down" {
		t.Fatalf("a state change must be reported once more as down, got %+v", rec.records)
	}
}

func TestAvailabilityFeedKeepsPoolsAndNetworksApart(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	subs := []availabilitySubject{
		pool("x", StateReady),
		{Type: networkSubjectType, Scope: networkScope, ID: "x", EnvironmentID: "env1", Name: "lan", State: StateReady},
	}
	f, _ := availFeed(rec, &subs)
	f.tick(context.Background())
	if len(rec.records) != 2 {
		t.Fatalf("a pool and a network sharing an id are two subjects, got %d reports", len(rec.records))
	}
	if rec.records[0].typ == rec.records[1].typ {
		t.Fatalf("the two reports must carry different subject types, got %+v", rec.records)
	}
}

func TestAvailabilityFeedSkipsWhenNotLeaderAndRereportsOnTakeover(t *testing.T) {
	rec := &fakeAvailRecorder{active: false}
	subs := []availabilitySubject{pool("a", StateReady)}
	f, _ := availFeed(rec, &subs)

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
	subs := []availabilitySubject{pool("a", StateReady)}
	f, _ := availFeed(rec, &subs)

	f.tick(context.Background())
	rec.recordErr = nil
	f.tick(context.Background())
	if len(rec.records) != 1 {
		t.Fatalf("a report that failed must be sent again, got %d", len(rec.records))
	}
}

func TestAvailabilityFeedClosesVanishedPoolsOnRefreshPass(t *testing.T) {
	rec := &fakeAvailRecorder{active: true}
	subs := []availabilitySubject{pool("a", StateReady), pool("b", StateReady)}
	f, clock := availFeed(rec, &subs)
	f.tick(context.Background())

	subs = subs[:1]
	*clock = clock.Add(availabilityRefresh)
	f.tick(context.Background())
	if got := rec.reconciled["compute_pool|env1"]; len(got) != 1 || got[0] != "pool/a" {
		t.Fatalf("the refresh pass must reconcile to the pools that remain, got %v", got)
	}
	if rec.scopes["compute_pool"] != 2 || rec.scopes["compute_network"] != 2 {
		t.Fatalf("each full pass reconciles both types' host scopes, got %v", rec.scopes)
	}
}

func TestAvailabilityFeedIsNilSafe(t *testing.T) {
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
