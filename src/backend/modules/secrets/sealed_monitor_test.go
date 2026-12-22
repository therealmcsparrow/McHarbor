// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// monitorEvents collects what the monitor published.
type monitorEvents struct {
	mu       sync.Mutex
	unavail  []sealedsecrets.StorageStatus
	resolved []sealedsecrets.StorageStatus
	bus      *hooks.Bus
}

func newMonitorEvents(t *testing.T) *monitorEvents {
	t.Helper()
	e := &monitorEvents{bus: hooks.NewBus()}
	var err error
	if _, err = hooks.Subscribe(e.bus, sealedsecrets.UnavailableEvent, func(_ context.Context, s sealedsecrets.StorageStatus) {
		e.mu.Lock()
		e.unavail = append(e.unavail, s)
		e.mu.Unlock()
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = hooks.Subscribe(e.bus, sealedsecrets.ResolvedEvent, func(_ context.Context, s sealedsecrets.StorageStatus) {
		e.mu.Lock()
		e.resolved = append(e.resolved, s)
		e.mu.Unlock()
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := e.bus.Close(context.Background()); err != nil {
			t.Logf("closing the bus: %v", err)
		}
	})
	return e
}

// settle closes the bus so every queued event has been delivered, then returns the counts.
func (e *monitorEvents) settle(t *testing.T) (unavailable, resolved int) {
	t.Helper()
	if err := e.bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.unavail), len(e.resolved)
}

func newTestMonitor(t *testing.T, probe func(ctx context.Context, envID, root string) error) (*sealedMonitor, *sealedStore, *monitorEvents) {
	t.Helper()
	_, store := sealedFixture(t)
	ev := newMonitorEvents(t)
	m := &sealedMonitor{store: store, probe: probe, bus: ev.bus, sweep: func(context.Context, string) {}}
	return m, store, ev
}

func TestMonitorRaisesAlertOnce(t *testing.T) {
	var mu sync.Mutex
	missing := true
	probe := func(context.Context, string, string) error {
		mu.Lock()
		defer mu.Unlock()
		if missing {
			return fmt.Errorf("marker gone: %w", docker.ErrSealedRootMissing)
		}
		return nil
	}
	ctx := context.Background()
	m, store, ev := newTestMonitor(t, probe)
	if err := store.SetAtRest(ctx, "envT", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}, "u"); err != nil {
		t.Fatal(err)
	}

	m.Tick(ctx)
	m.Tick(ctx)
	rec, err := store.StorageRecord(ctx, "envT")
	if err != nil || rec.VerifiedState != sealedStateUnavailable {
		t.Fatalf("an outage must be recorded: %+v %v", rec, err)
	}

	mu.Lock()
	missing = false
	mu.Unlock()
	m.Tick(ctx)
	m.Tick(ctx)
	rec, err = store.StorageRecord(ctx, "envT")
	if err != nil {
		t.Fatal(err)
	}
	if rec.VerifiedState != sealedStateOK {
		t.Fatalf("a restored root must read ok: %+v", rec)
	}
	un, res := ev.settle(t)
	if un != 1 || res != 1 {
		t.Fatalf("two missing ticks give one unavailable, a restore one resolved; got %d/%d", un, res)
	}
}

func TestMonitorCoversOnlyTPMEnvironments(t *testing.T) {
	var mu sync.Mutex
	var probed []string
	probe := func(_ context.Context, envID, _ string) error {
		mu.Lock()
		probed = append(probed, envID)
		mu.Unlock()
		return nil
	}
	ctx := context.Background()
	m, store, _ := newTestMonitor(t, probe)
	if err := store.SetAtRest(ctx, "envPlain", sealedsecrets.AtRest{Mode: docker.AtRestPlain}, "u"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetAtRest(ctx, "envTPM", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}, "u"); err != nil {
		t.Fatal(err)
	}
	m.Tick(ctx)
	if len(probed) != 1 || probed[0] != "envTPM" {
		t.Fatalf("only a TPM environment is probed, got %v", probed)
	}
}

func TestMonitorSkipsUnreachableDaemonWithoutAnAlert(t *testing.T) {
	probe := func(context.Context, string, string) error { return errors.New("daemon unreachable") }
	ctx := context.Background()
	m, store, _ := newTestMonitor(t, probe)
	if err := store.SetAtRest(ctx, "envT", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}, "u"); err != nil {
		t.Fatal(err)
	}
	m.Tick(ctx)
	rec, err := store.StorageRecord(ctx, "envT")
	if err != nil {
		t.Fatal(err)
	}
	if rec.VerifiedState != "" {
		t.Fatalf("a daemon that did not answer says nothing about the root: %+v", rec)
	}
}

func TestMonitorSkipsDemoMode(t *testing.T) {
	called := false
	probe := func(context.Context, string, string) error { called = true; return nil }
	ctx := context.Background()
	m, store, _ := newTestMonitor(t, probe)
	m.demo = func() bool { return true }
	if err := store.SetAtRest(ctx, "envT", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}, "u"); err != nil {
		t.Fatal(err)
	}
	m.Tick(ctx)
	if called {
		t.Fatal("demo mode must not probe anything")
	}
}

// helperDaemon answers the container list and removals the sweep makes.
type helperDaemon struct {
	helperctr.Docker
	items   []container.Summary
	removed []string
}

func (h *helperDaemon) ContainerList(context.Context, client.ContainerListOptions) (client.ContainerListResult, error) {
	return client.ContainerListResult{Items: h.items}, nil
}

func (h *helperDaemon) ContainerRemove(_ context.Context, id string, _ client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	h.removed = append(h.removed, id)
	return client.ContainerRemoveResult{}, nil
}

func TestSweepRemovesOnlyOldSealedHelpers(t *testing.T) {
	now := time.Now()
	old := now.Add(-time.Hour).Unix()
	fresh := now.Add(-time.Minute).Unix()
	d := &helperDaemon{items: []container.Summary{
		{ID: "oldseeder", Created: old, Labels: map[string]string{docker.SecretVolumeLabel: "seeder"}},
		{ID: "freshseeder", Created: fresh, Labels: map[string]string{docker.SecretVolumeLabel: "seeder"}},
		{ID: "oldview", Created: old, Labels: map[string]string{helperctr.Label: sealedViewPurpose}},
		{ID: "oldother", Created: old, Labels: map[string]string{helperctr.Label: "volume-browse"}},
		{ID: "plex", Created: old, Labels: map[string]string{"app": "plex"}},
		{ID: "sealedvolowner", Created: old, Labels: map[string]string{docker.SecretVolumeLabel: "true"}},
	}}
	n := sweepSealedHelpers(context.Background(), d, now)
	if n != 2 {
		t.Fatalf("removed %d, want the old seeder and the old view helper", n)
	}
	want := map[string]bool{"oldseeder": true, "oldview": true}
	for _, id := range d.removed {
		if !want[id] {
			t.Fatalf("removed %s, which is not an old sealed helper (all %v)", id, d.removed)
		}
	}
}

// TestMonitorSweepsDirsOnlyUnderAMountedRoot is re-review finding 1: a TPM volume removed while a
// container held it leaves its directory, so the monitor sweeps orphans, but only where it just saw
// the marker; an unmounted or unreachable root is never swept.
func TestMonitorSweepsDirsOnlyUnderAMountedRoot(t *testing.T) {
	missing := fmt.Errorf("probe: %w", docker.ErrSealedRootMissing)
	for _, tc := range []struct {
		name  string
		probe error
		want  bool
	}{
		{"marker seen", nil, true},
		{"marker missing", missing, false},
		{"daemon unreachable", errors.New("dial"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, store, _ := newTestMonitor(t, func(context.Context, string, string) error { return tc.probe })
			ctx := t.Context()
			var swept []string
			m.volumes = func(context.Context, string) ([]string, error) { return nil, nil }
			m.dirSweep = func(_ context.Context, envID, root string, _ []string) { swept = append(swept, envID+":"+root) }
			if err := store.SetAtRest(ctx, "envTPM", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}, "u"); err != nil {
				t.Fatal(err)
			}
			m.Tick(ctx)
			m.Tick(ctx)
			if got := len(swept) > 0; got != tc.want {
				t.Fatalf("swept %v, want sweep %v", swept, tc.want)
			}
			if tc.want && swept[0] != "envTPM:/sealed" {
				t.Fatalf("swept %v", swept)
			}
		})
	}
}

// TestDirSweepKeepsEveryEnvironmentsVolumes is re-review finding 2: two TPM environments may share a
// root, so each sweep keeps the volumes of all of them, and one that cannot list stops the sweep.
func TestDirSweepKeepsEveryEnvironmentsVolumes(t *testing.T) {
	m, store, _ := newTestMonitor(t, func(context.Context, string, string) error { return nil })
	ctx := t.Context()
	for _, env := range []string{"envA", "envB"} {
		if err := store.SetAtRest(ctx, env, sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/shared"}, "u"); err != nil {
			t.Fatal(err)
		}
	}
	lists := map[string][]string{"envA": {"vol-a"}, "envB": {"vol-b"}}
	var failB bool
	m.volumes = func(_ context.Context, envID string) ([]string, error) {
		if failB && envID == "envB" {
			return nil, errors.New("agent offline")
		}
		return lists[envID], nil
	}
	got := map[string][]string{}
	m.dirSweep = func(_ context.Context, envID, _ string, keep []string) { got[envID] = keep }
	m.Tick(ctx)
	for _, env := range []string{"envA", "envB"} {
		if k := strings.Join(got[env], ","); !strings.Contains(k, "vol-a") || !strings.Contains(k, "vol-b") {
			t.Fatalf("%s swept keeping only %q", env, k)
		}
	}
	failB = true
	got = map[string][]string{}
	m.Tick(ctx)
	if len(got) != 0 {
		t.Fatalf("an environment that cannot list its volumes must stop the sweep, swept %v", got)
	}
}
