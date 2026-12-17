// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"testing"
	"time"

	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
)

// pluginSideRecorder is the interface a plugin declares itself and asserts on
// host.Lifecycle; only builtin and standard-library types cross, so the ABI never moves.
type pluginSideRecorder interface {
	AvailabilityActive() bool
	RecordAvailability(ctx context.Context, environmentID, subjectType, subjectID, subjectName, groupKey, status, detail string, at time.Time) error
	ReconcileAvailability(ctx context.Context, environmentID, subjectType, scope string, present []string, at time.Time) error
	MarkAvailabilityUnknown(ctx context.Context, environmentID, subjectType, scope, detail string, at time.Time) error
	ReconcileAvailabilityScopes(ctx context.Context, subjectType string, live map[string][]string, at time.Time) error
}

type nopLifecycle struct{}

func (nopLifecycle) Record(context.Context, string, LifecycleRecord) error { return nil }

type captureRecorder struct {
	accepting bool
	slug      string
	report    availabilityc.PluginReport
	scope     string
	present   []string
	detail    string
	live      map[string][]string
}

func (c *captureRecorder) RecordFromPlugin(_ context.Context, slug string, r availabilityc.PluginReport) error {
	c.slug, c.report = slug, r
	return nil
}

func (c *captureRecorder) ReconcileFromPlugin(_ context.Context, slug, _, _, scope string, present []string, _ time.Time) error {
	c.slug, c.scope, c.present = slug, scope, present
	return nil
}

func (c *captureRecorder) MarkUnknownFromPlugin(_ context.Context, slug, _, _, scope, detail string, _ time.Time) error {
	c.slug, c.scope, c.detail = slug, scope, detail
	return nil
}

func (c *captureRecorder) ReconcileScopesFromPlugin(_ context.Context, slug, _ string, live map[string][]string, _ time.Time) error {
	c.slug, c.live = slug, live
	return nil
}

func (c *captureRecorder) Accepting() bool { return c.accepting }

// TestLifecycleHandleCarriesTheAvailabilityRecorder: a plugin reaches the recorder by
// asserting its own interface on the existing Lifecycle handle, and every call is stamped
// with the plugin's slug by the host, never by the plugin.
func TestLifecycleHandleCarriesTheAvailabilityRecorder(t *testing.T) {
	rec := &captureRecorder{accepting: true}
	handle := lifecycleHandleFor(nopLifecycle{}, rec, "addon-x")
	avail, ok := handle.(pluginSideRecorder)
	if !ok {
		t.Fatal("the Lifecycle handle does not offer the availability recorder")
	}
	if !avail.AvailabilityActive() {
		t.Fatal("an accepting recorder reads inactive")
	}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := avail.RecordAvailability(t.Context(), "e1", "x_pod", "c1/uid", "web-0", "ns", "up", "Running", at); err != nil {
		t.Fatal(err)
	}
	want := availabilityc.PluginReport{EnvironmentID: "e1", SubjectType: "x_pod", SubjectID: "c1/uid", SubjectName: "web-0", GroupKey: "ns", Status: "up", Detail: "Running", At: at}
	if rec.slug != "addon-x" || rec.report != want {
		t.Fatalf("recorded %s %+v", rec.slug, rec.report)
	}
	if err := avail.ReconcileAvailability(t.Context(), "e1", "x_pod", "c1/", []string{"c1/uid"}, at); err != nil || rec.scope != "c1/" || len(rec.present) != 1 {
		t.Fatalf("reconcile: %v %q %v", err, rec.scope, rec.present)
	}
	rec.slug = ""
	if err := avail.MarkAvailabilityUnknown(t.Context(), "e1", "x_pod", "c2/", "cluster_unreachable", at); err != nil || rec.slug != "addon-x" || rec.detail != "cluster_unreachable" {
		t.Fatalf("mark unknown: %v %q %q", err, rec.slug, rec.detail)
	}
	rec.slug = ""
	if err := avail.ReconcileAvailabilityScopes(t.Context(), "x_pod", map[string][]string{"e1": {"c1/"}}, at); err != nil || rec.slug != "addon-x" || len(rec.live["e1"]) != 1 {
		t.Fatalf("scopes: %v %q %v", err, rec.slug, rec.live)
	}
	rec.accepting = false
	if avail.AvailabilityActive() {
		t.Fatal("a non-leader node reads active")
	}
}

// TestLifecycleHandleWithoutARecorder: with no recorder wired the methods still exist and
// say so, so a plugin's report fails visibly instead of vanishing.
func TestLifecycleHandleWithoutARecorder(t *testing.T) {
	avail, ok := lifecycleHandleFor(nopLifecycle{}, nil, "addon-x").(pluginSideRecorder)
	if !ok {
		t.Fatal("the handle lost the method set when no recorder is wired")
	}
	if avail.AvailabilityActive() {
		t.Fatal("a host with no recorder reads active")
	}
	if err := avail.RecordAvailability(t.Context(), "e1", "x_pod", "uid", "", "", "up", "", time.Now()); !errors.Is(err, ErrNoAvailabilityRecorder) {
		t.Fatalf("err = %v, want ErrNoAvailabilityRecorder", err)
	}
}
