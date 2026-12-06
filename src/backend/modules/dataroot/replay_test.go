// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"slices"
	"testing"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// collectChanged gathers every Changed published on f's bus.
func collectChanged(t *testing.T, f *routeFixture) chan dr.Changed {
	t.Helper()
	out := make(chan dr.Changed, 16)
	if _, err := hooks.Subscribe(f.bus, dr.ChangedEvent, func(_ context.Context, c dr.Changed) { out <- c }); err != nil {
		t.Fatal(err)
	}
	return out
}

func drain(ch chan dr.Changed, wait time.Duration) []dr.Changed {
	var out []dr.Changed
	deadline := time.After(wait)
	for {
		select {
		case c := <-ch:
			out = append(out, c)
		case <-deadline:
			return out
		}
	}
}

// TestReplayAnnouncesEveryRootOnStartAndToEveryLaterPlugin is AC 3: a plugin that loads after a
// root was set hears it as a replay, once per environment with a root, and an environment
// without one is not announced. Before Start a load is silent, because Start replays anyway.
func TestReplayAnnouncesEveryRootOnStartAndToEveryLaterPlugin(t *testing.T) {
	f := newRouteFixture(t)
	mustPut(t, f.svc.store, envAgent, "/srv/data", 24)
	mustPut(t, f.svc.store, envTCP, "", 24)
	got := collectChanged(t, f)
	rep := NewReplayer(f.svc)

	rep.PluginLoaded("early", nil)
	if evs := drain(got, 200*time.Millisecond); len(evs) != 0 {
		t.Fatalf("a plugin loaded before start replayed %v", evs)
	}
	if err := rep.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	evs := drain(got, 500*time.Millisecond)
	if len(evs) != 1 || evs[0].EnvironmentID != envAgent || evs[0].DataRoot != "/srv/data" || evs[0].Reason != ChangeReplay {
		t.Fatalf("start replay = %+v, want one replay of %s", evs, envAgent)
	}
	rep.PluginLoaded("late", nil)
	evs = drain(got, 500*time.Millisecond)
	if len(evs) != 1 || evs[0].Reason != ChangeReplay || evs[0].EnvironmentID != envAgent {
		t.Fatalf("late plugin replay = %+v", evs)
	}
	rep.PluginUnloaded("late")
	if evs := drain(got, 200*time.Millisecond); len(evs) != 0 {
		t.Fatalf("an unload replayed %v", evs)
	}
}

// TestReplayWithNoRootsIsSilentAndNilSafe covers absence: no roots, no events; a nil replayer
// (module not linked) hears loads without panicking.
func TestReplayWithNoRootsIsSilentAndNilSafe(t *testing.T) {
	f := newRouteFixture(t)
	got := collectChanged(t, f)
	rep := NewReplayer(f.svc)
	if err := rep.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	rep.PluginLoaded("p", nil)
	if evs := drain(got, 200*time.Millisecond); len(evs) != 0 {
		t.Fatalf("replayed %v with no roots", evs)
	}
	var none *Replayer
	none.PluginLoaded("p", nil)
	none.PluginUnloaded("p")
	if err := none.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// TestReplayModuleStartsAfterThePluginRuntime guards the boot order: the replay module takes the
// plugin runtime Optional, so it mounts and starts after the plugins loaded at boot have attached.
func TestReplayModuleStartsAfterThePluginRuntime(t *testing.T) {
	plugins := module.New("fake.plugins", func(r module.Registrar) error {
		module.Provide(r, pluginsc.Key)
		return nil
	})
	svc := module.New("fake.dataroot", func(r module.Registrar) error {
		module.Provide(r, ReplayerKey)
		return nil
	})
	h := module.NewHost()
	if err := h.Add(replayModule(), svc, plugins); err != nil {
		t.Fatal(err)
	}
	order, err := h.Plan()
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) int { return slices.Index(order, name) }
	if at("dataroot.replay") < 0 || at("dataroot.replay") < at("fake.plugins") {
		t.Fatalf("order %v: dataroot.replay must come after the plugin runtime", order)
	}
}
