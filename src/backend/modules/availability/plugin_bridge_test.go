// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"errors"
	"testing"
	"time"

	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

func testCaps() *plugincaps.Registry {
	reg := plugincaps.NewRegistry()
	reg.Set("addon-one", []plugincaps.Capability{{Kind: plugincaps.KindAvailabilitySource, SubjectType: "one_pod", Permission: "one.view"}})
	reg.Set("addon-two", []plugincaps.Capability{{Kind: plugincaps.KindAvailabilitySource, SubjectType: SubjectContainer, Permission: "two.view"}})
	return reg
}

func bridgeFixture(t *testing.T) (*PluginBridge, func(string) int) {
	t.Helper()
	database := newTestDB(t)
	return NewPluginBridge(NewStore(database), testCaps(), nil), func(where string) int { return countRows(t, database, where) }
}

func report(subjType, id, status string, at time.Time) availabilityc.PluginReport {
	return availabilityc.PluginReport{EnvironmentID: "e1", SubjectType: subjType, SubjectID: id, SubjectName: id, GroupKey: "ns", Status: status, Detail: "Running", At: at}
}

// TestPluginBridgeRecordsOnlyDeclaredTypes: a plugin records spans for the subject type it
// declared and nothing else: not an undeclared type, not another plugin's, not a host type.
func TestPluginBridgeRecordsOnlyDeclaredTypes(t *testing.T) {
	b, rows := bridgeFixture(t)
	ctx := t.Context()
	if err := b.RecordFromPlugin(ctx, "addon-one", report("one_pod", "c1/uid-1", StatusUp, t0)); err != nil {
		t.Fatal(err)
	}
	refused := []struct {
		slug string
		rep  availabilityc.PluginReport
	}{
		{"addon-three", report("one_pod", "c1/uid-2", StatusUp, t0)},
		{"addon-one", report("two_vm", "c1/uid-2", StatusUp, t0)},
		{"addon-two", report(SubjectContainer, "web", StatusUp, t0)},
		{"addon-one", report("one_pod", "c1/uid-2", "sideways", t0)},
		{"addon-one", report("one_pod", "", StatusUp, t0)},
	}
	for _, r := range refused {
		if err := b.RecordFromPlugin(ctx, r.slug, r.rep); !errors.Is(err, ErrPluginReport) {
			t.Errorf("%s %s/%s/%s: err = %v, want ErrPluginReport", r.slug, r.rep.SubjectType, r.rep.SubjectID, r.rep.Status, err)
		}
	}
	if n := rows("1=1"); n != 1 {
		t.Fatalf("spans = %d, want only the declared report", n)
	}
	if rows("subject_type = 'one_pod' AND group_key = 'ns' AND detail = 'Running'") != 1 {
		t.Fatal("the declared report lost its group or detail")
	}
}

// TestPluginBridgeOnlyOnTheLeader: every node polls, but only the reconcile leader records,
// so a cluster writes each pod's history once.
func TestPluginBridgeOnlyOnTheLeader(t *testing.T) {
	database := newTestDB(t)
	leader := false
	b := NewPluginBridge(NewStore(database), testCaps(), func() bool { return leader })
	if b.Accepting() {
		t.Fatal("a follower reads accepting")
	}
	if err := b.RecordFromPlugin(t.Context(), "addon-one", report("one_pod", "c1/uid-1", StatusUp, t0)); !errors.Is(err, ErrNotLeader) {
		t.Fatalf("follower record = %v, want ErrNotLeader", err)
	}
	leader = true
	if err := b.RecordFromPlugin(t.Context(), "addon-one", report("one_pod", "c1/uid-1", StatusUp, t0)); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "1=1") != 1 {
		t.Fatal("the leader's report did not land, or the follower's did")
	}
}

// TestPluginBridgeReconcileIsScopedToTheCluster: two clusters linked to one environment
// each reconcile only their own pods, and a refused scope closes nothing.
func TestPluginBridgeReconcileIsScopedToTheCluster(t *testing.T) {
	b, rows := bridgeFixture(t)
	ctx := t.Context()
	for _, id := range []string{"c1/a", "c1/b", "c2/x"} {
		if err := b.RecordFromPlugin(ctx, "addon-one", report("one_pod", id, StatusUp, t0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.ReconcileFromPlugin(ctx, "addon-two", "e1", "one_pod", "c1/", nil, t0.Add(time.Minute)); !errors.Is(err, ErrPluginReport) {
		t.Fatalf("another plugin's reconcile = %v, want ErrPluginReport", err)
	}
	if err := b.ReconcileFromPlugin(ctx, "addon-one", "e1", "one_pod", "", nil, t0.Add(time.Minute)); !errors.Is(err, ErrPluginReport) {
		t.Fatalf("an unscoped reconcile = %v, want ErrPluginReport", err)
	}
	if err := b.ReconcileFromPlugin(ctx, "addon-one", "e1", "one_pod", "c1/", []string{"c1/a"}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if rows("subject_id = 'c1/b' AND ended_at IS NULL") != 0 {
		t.Fatal("the vanished pod kept its open span")
	}
	if rows("subject_id IN ('c1/a', 'c2/x') AND ended_at IS NULL") != 2 {
		t.Fatal("a reconcile of one cluster closed another cluster's pod")
	}
}

// TestPluginBridgeMarksAnUnreachableClusterUnknown: a cluster the plugin cannot read turns
// its pods unknown, and only its own.
func TestPluginBridgeMarksAnUnreachableClusterUnknown(t *testing.T) {
	b, rows := bridgeFixture(t)
	ctx := t.Context()
	for _, id := range []string{"c1/a", "c2/x"} {
		if err := b.RecordFromPlugin(ctx, "addon-one", report("one_pod", id, StatusUp, t0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.MarkUnknownFromPlugin(ctx, "addon-one", "e1", "one_pod", "c1/", "cluster_unreachable", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if rows("subject_id = 'c1/a' AND status = 'unknown' AND ended_at IS NULL") != 1 {
		t.Fatal("the unreachable cluster's pod did not turn unknown")
	}
	if rows("subject_id = 'c2/x' AND status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("another cluster's pod was touched")
	}
}

// TestScopesNoLongerReportedAreClosed: a cluster deleted, unlinked from its environment or
// relinked to another one stops being reported there, and its open pod spans close.
func TestScopesNoLongerReportedAreClosed(t *testing.T) {
	database := newTestDB(t)
	b := NewPluginBridge(NewStore(database), testCaps(), nil)
	ctx := t.Context()
	put := func(env, id string) {
		r := report("one_pod", id, StatusUp, t0)
		r.EnvironmentID = env
		if err := b.RecordFromPlugin(ctx, "addon-one", r); err != nil {
			t.Fatal(err)
		}
	}
	put("e1", "kept/a")
	put("e1", "deleted/b")
	put("e2", "unlinked/c")
	put("e1", "moved/d")
	// kept stays in e1; deleted and unlinked are gone; moved is now linked to e2.
	live := map[string][]string{"e1": {"kept/"}, "e2": {"moved/"}}
	if err := b.ReconcileScopesFromPlugin(ctx, "addon-two", "one_pod", live, t0.Add(time.Minute)); !errors.Is(err, ErrPluginReport) {
		t.Fatalf("another plugin's scope reconcile = %v, want ErrPluginReport", err)
	}
	if err := b.ReconcileScopesFromPlugin(ctx, "addon-one", "one_pod", map[string][]string{"e1": {"bad"}}, t0.Add(time.Minute)); !errors.Is(err, ErrPluginReport) {
		t.Fatalf("a malformed scope = %v, want ErrPluginReport", err)
	}
	if err := b.ReconcileScopesFromPlugin(ctx, "addon-one", "one_pod", live, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "ended_at IS NULL") != 1 || countRows(t, database, "subject_id = 'kept/a' AND ended_at IS NULL") != 1 {
		t.Fatal("want only the still-reported cluster's pod open; deleted, unlinked and relinked-away pods closed")
	}
}

// TestStalePluginSpansTurnUnknown: a pod span nobody confirmed for StaleAfter turns unknown;
// one a complete list confirmed stays.
func TestStalePluginSpansTurnUnknown(t *testing.T) {
	database := newTestDB(t)
	reg := testCaps()
	b := NewPluginBridge(NewStore(database), reg, nil)
	ctx := t.Context()
	for _, id := range []string{"c1/seen", "c2/silent"} {
		if err := b.RecordFromPlugin(ctx, "addon-one", report("one_pod", id, StatusUp, t0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.ReconcileFromPlugin(ctx, "addon-one", "e1", "one_pod", "c1/", []string{"c1/seen"}, t0.Add(8*time.Minute)); err != nil {
		t.Fatal(err)
	}
	rec := NewReconciler(NewService(database), nil, reg, nil, "", discardLogger())
	rec.markOrphanedSources(ctx, t0.Add(StaleAfter+time.Minute))
	if countRows(t, database, "subject_id = 'c2/silent' AND status = 'unknown' AND detail = 'stale' AND ended_at IS NULL") != 1 {
		t.Fatal("an unconfirmed pod span stayed up")
	}
	if countRows(t, database, "subject_id = 'c1/seen' AND status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("a confirmed pod span was marked stale")
	}
}

// TestUnloadedSourceTurnsUnknown: when no loaded plugin declares a type any more (disabled,
// uninstalled), the reconcile turns its open spans unknown instead of leaving them up.
func TestUnloadedSourceTurnsUnknown(t *testing.T) {
	database := newTestDB(t)
	reg := testCaps()
	b := NewPluginBridge(NewStore(database), reg, nil)
	if err := b.RecordFromPlugin(t.Context(), "addon-one", report("one_pod", "c1/a", StatusUp, t0)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(database).Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	rec := NewReconciler(NewService(database), nil, reg, nil, "", discardLogger())
	rec.markOrphanedSources(t.Context(), t0.Add(time.Minute))
	if countRows(t, database, "status = 'up' AND ended_at IS NULL") != 2 {
		t.Fatal("a loaded source's or a container's span was touched")
	}
	reg.Remove("addon-one")
	rec.markOrphanedSources(t.Context(), t0.Add(2*time.Minute))
	if countRows(t, database, "subject_type = 'one_pod' AND status = 'unknown' AND detail = 'source_unavailable' AND ended_at IS NULL") != 1 {
		t.Fatal("an unloaded source's pod stayed up")
	}
	if countRows(t, database, "subject_type = 'container' AND status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("a host container was marked by the plugin sweep")
	}
}
