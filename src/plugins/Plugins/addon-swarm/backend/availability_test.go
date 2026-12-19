// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moby/moby/api/types/swarm"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type avRecord struct{ env, subjectType, id, name, group, status, detail string }

type fakeRecorder struct {
	inactive bool
	records  []avRecord
	reconcil map[string][]string
	marks    []string
	live     map[string][]string
}

func (f *fakeRecorder) AvailabilityActive() bool { return !f.inactive }
func (f *fakeRecorder) RecordAvailability(_ context.Context, env, st, id, name, group, status, detail string, _ time.Time) error {
	f.records = append(f.records, avRecord{env, st, id, name, group, status, detail})
	return nil
}
func (f *fakeRecorder) ReconcileAvailability(_ context.Context, env, _, _ string, present []string, _ time.Time) error {
	if f.reconcil == nil {
		f.reconcil = map[string][]string{}
	}
	f.reconcil[env] = present
	return nil
}
func (f *fakeRecorder) MarkAvailabilityUnknown(_ context.Context, env, _, _, _ string, _ time.Time) error {
	f.marks = append(f.marks, env)
	return nil
}
func (f *fakeRecorder) ReconcileAvailabilityScopes(_ context.Context, _ string, live map[string][]string, _ time.Time) error {
	f.live = live
	return nil
}

type plainLifecycle struct{}

func (plainLifecycle) Record(context.Context, plugin.LifecycleEvent) error { return nil }

type lifecycleWithAvailability struct {
	plainLifecycle
	*fakeRecorder
}

func svcWith(running, desired uint64) swarm.Service {
	s := swarm.Service{ID: "svc1"}
	s.Spec.Name = "web"
	s.ServiceStatus = &swarm.ServiceStatus{RunningTasks: running, DesiredTasks: desired}
	return s
}

func TestServiceAvailabilityMapping(t *testing.T) {
	job := svcWith(0, 1)
	job.Spec.Mode.ReplicatedJob = &swarm.ReplicatedJob{}
	noStatus := swarm.Service{ID: "x"}
	cases := []struct {
		name       string
		svc        swarm.Service
		wantStatus string
		wantSkip   bool
	}{
		{"all running", svcWith(3, 3), "up", false},
		{"some running", svcWith(1, 3), "degraded", false},
		{"none running", svcWith(0, 3), "down", false},
		{"scaled to zero", svcWith(0, 0), "down", false},
		{"no counts", noStatus, "unknown", false},
		{"job service", job, "", true},
	}
	for _, c := range cases {
		status, _, skip := serviceAvailability(c.svc)
		if status != c.wantStatus || skip != c.wantSkip {
			t.Errorf("%s: got (%q, skip=%v), want (%q, skip=%v)", c.name, status, skip, c.wantStatus, c.wantSkip)
		}
	}
}

func TestReportEnvironmentRecordsOnePerServiceAndReconciles(t *testing.T) {
	rec := &fakeRecorder{}
	a, b := svcWith(1, 2), svcWith(2, 2)
	a.ID, b.ID, b.Spec.Name = "a", "b", "api"
	list := func(context.Context, string) ([]swarm.Service, error) { return []swarm.Service{a, b}, nil }
	if err := reportEnvironment(context.Background(), rec, list, "env1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(rec.records) != 2 {
		t.Fatalf("records = %d, want one per service", len(rec.records))
	}
	if rec.records[0].id != "env1/a" || rec.records[0].status != "degraded" || rec.records[1].status != "up" {
		t.Errorf("unexpected records: %+v", rec.records)
	}
	if got := rec.reconcil["env1"]; len(got) != 2 {
		t.Errorf("reconcile present = %v, want both ids", got)
	}
}

func TestReportEnvironmentsLiveSetAndUnknown(t *testing.T) {
	rec := &fakeRecorder{}
	list := func(_ context.Context, env string) ([]swarm.Service, error) {
		switch env {
		case "ok":
			return []swarm.Service{svcWith(1, 1)}, nil
		case "worker":
			return nil, ErrNotManager
		}
		return nil, errors.New("boom")
	}
	reportEnvironments(context.Background(), rec, list, []string{"ok", "worker", "down"}, func(string, ...any) {})
	if _, ok := rec.live["worker"]; ok {
		t.Error("a non-manager environment must drop out of the live set")
	}
	if _, ok := rec.live["ok"]; !ok {
		t.Error("a reporting environment must stay in the live set")
	}
	if len(rec.marks) != 1 || rec.marks[0] != "down" || len(rec.live["down"]) != 1 {
		t.Errorf("unreadable environment must be marked unknown and stay live; marks=%v live=%v", rec.marks, rec.live)
	}
}

func TestAvailabilityRecorderOf(t *testing.T) {
	if _, ok := availabilityRecorderOf(nil); ok {
		t.Error("a nil handle has no recorder")
	}
	if _, ok := availabilityRecorderOf(plainLifecycle{}); ok {
		t.Error("a host that predates the recorder must leave the feed off")
	}
	if _, ok := availabilityRecorderOf(lifecycleWithAvailability{fakeRecorder: &fakeRecorder{}}); !ok {
		t.Error("a handle with the recorder methods must be found")
	}
}

func TestAvailabilityReportSkipsWhenNotLeader(t *testing.T) {
	called := false
	list := func(context.Context, string) ([]swarm.Service, error) {
		called = true
		return []swarm.Service{svcWith(1, 1)}, nil
	}
	rec := &fakeRecorder{inactive: true}
	f := &availabilityFeed{rec: rec}
	f.report(context.Background(), list, []string{"env1"}, func(string, ...any) {})
	if called || len(rec.records) != 0 || rec.live != nil {
		t.Error("a follower must not read the daemons or report")
	}
	rec.inactive = false
	f.report(context.Background(), list, []string{"env1"}, func(string, ...any) {})
	if !called || len(rec.records) != 1 {
		t.Error("the leader must report")
	}
}

func TestAvailabilityFeedNilSafeWithoutRecorder(t *testing.T) {
	p := &SwarmPlugin{handler: &Handler{}}
	p.startAvailabilityFeed()
	if p.availability != nil {
		t.Fatal("no recorder on the host must leave the feed off")
	}
	p.stopAvailabilityFeed()
}

func TestServiceAvailabilityDetailIgnoresCounts(t *testing.T) {
	_, a, _ := serviceAvailability(svcWith(1, 5))
	_, b, _ := serviceAvailability(svcWith(2, 5))
	if a != b {
		t.Errorf("detail changed with the count (%q vs %q); it would open a span per change", a, b)
	}
}
