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

type avRecord struct{ env, subjectType, id, name, status, detail string }

type fakeRecorder struct {
	inactive bool
	records  []avRecord
	reconcil map[string][]string
	marks    []string
	live     map[string][]string
}

func (f *fakeRecorder) AvailabilityActive() bool { return !f.inactive }
func (f *fakeRecorder) RecordAvailability(_ context.Context, env, st, id, name, _, status, detail string, _ time.Time) error {
	f.records = append(f.records, avRecord{env, st, id, name, status, detail})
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

func TestPodAvailabilityMapping(t *testing.T) {
	cases := map[string]string{
		"Running": "up", "Degraded": "degraded", "Paused": "degraded",
		"Created": "down", "Stopped": "down", "Exited": "down", "Dead": "down", "Error": "down",
		"Mystery": "unknown",
	}
	for in, want := range cases {
		if got, detail := podAvailability(Pod{Status: in}); got != want || detail != in {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", in, got, detail, want, in)
		}
	}
}

func TestReportEnvironmentRecordsOnePerPodAndReconciles(t *testing.T) {
	rec := &fakeRecorder{}
	pods := []Pod{{ID: "a", Name: "web", Status: "Running"}, {ID: "b", Name: "db", Status: "Exited"}, {Name: "noid"}}
	list := func(context.Context, string) ([]Pod, error) { return pods, nil }
	if err := reportEnvironment(context.Background(), rec, list, "env1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(rec.records) != 2 {
		t.Fatalf("records = %d, want one per identified pod", len(rec.records))
	}
	if rec.records[0].id != "env1/a" || rec.records[0].status != "up" || rec.records[1].status != "down" {
		t.Errorf("unexpected records: %+v", rec.records)
	}
	if got := rec.reconcil["env1"]; len(got) != 2 {
		t.Errorf("reconcile present = %v, want both ids", got)
	}
}

func TestReportEnvironmentsLiveSetAndUnknown(t *testing.T) {
	rec := &fakeRecorder{}
	list := func(_ context.Context, env string) ([]Pod, error) {
		switch env {
		case "ok":
			return []Pod{{ID: "a", Status: "Running"}}, nil
		case "docker":
			return nil, ErrNotPodman
		}
		return nil, errors.New("boom")
	}
	reportEnvironments(context.Background(), rec, list, []string{"ok", "docker", "down"}, func(string, ...any) {})
	if _, ok := rec.live["docker"]; ok {
		t.Error("a non-Podman environment must drop out of the live set")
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
	list := func(context.Context, string) ([]Pod, error) {
		called = true
		return []Pod{{ID: "a", Status: "Running"}}, nil
	}
	rec := &fakeRecorder{inactive: true}
	f := &availabilityFeed{rec: rec}
	f.report(context.Background(), list, []string{"env1"}, func(string, ...any) {})
	if called || len(rec.records) != 0 || rec.live != nil {
		t.Error("a follower must not read the engines or report")
	}
	rec.inactive = false
	f.report(context.Background(), list, []string{"env1"}, func(string, ...any) {})
	if !called || len(rec.records) != 1 {
		t.Error("the leader must report")
	}
}

func TestAvailabilityFeedNilSafeWithoutRecorder(t *testing.T) {
	p := &PodmanPlugin{}
	p.startAvailabilityFeed()
	if p.availability != nil {
		t.Fatal("no recorder on the host must leave the feed off")
	}
	p.stopAvailabilityFeed()
}

func TestReportEnvironmentsOfflineAgentIsQuietUnknown(t *testing.T) {
	rec := &fakeRecorder{}
	logged := 0
	list := func(context.Context, string) ([]Pod, error) { return nil, ErrAgentOffline }
	reportEnvironments(context.Background(), rec, list, []string{"e"}, func(string, ...any) { logged++ })
	if logged != 0 || len(rec.marks) != 1 || len(rec.live["e"]) != 1 {
		t.Errorf("logged=%d marks=%v live=%v", logged, rec.marks, rec.live)
	}
	list = func(context.Context, string) ([]Pod, error) { return nil, ErrAgentNoSocket }
	rec = &fakeRecorder{}
	reportEnvironments(context.Background(), rec, list, []string{"e"}, func(string, ...any) { logged++ })
	if logged != 0 || len(rec.marks) != 0 {
		t.Errorf("a no-socket environment must be dropped silently; logged=%d marks=%v", logged, rec.marks)
	}
}
