// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"fmt"
	"sync/atomic"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ChangeReplay is the Changed reason of a root announced again rather than changed: at start-up,
// and to a plugin that loads after the root was set.
const ChangeReplay = "replay"

// ReplayerKey hands the replayer to the plugin host, which lists it among the runtime's plugin
// listeners; taking it Optional there is what mounts this module before the plugin runtime.
var ReplayerKey = module.NewKey[*Replayer]("dataroot.replayer")

// Replayer re-announces every stored root so a plugin that keeps its own copy of it (compute's
// locations) never has to read this module's tables. It stays silent until Start, because the
// start-up replay already covers every plugin loaded during boot.
type Replayer struct {
	svc     *Service
	started atomic.Bool
}

// NewReplayer returns a Replayer over svc's store and bus.
func NewReplayer(svc *Service) *Replayer { return &Replayer{svc: svc} }

// Start replays every root once and lets later plugin loads replay too. A nil Replayer is a
// module that is not linked, and does nothing.
func (r *Replayer) Start(ctx context.Context) error {
	if r == nil || r.svc == nil {
		return nil
	}
	r.started.Store(true)
	_, err := r.svc.Replay(ctx)
	return err
}

// PluginLoaded replays every root on the bus. The loader attaches the plugin's hook
// subscriptions before it calls this, so the plugin that just loaded is among the receivers;
// the others hear a replay, which by definition changes nothing for them.
func (r *Replayer) PluginLoaded(slug string, _ any) {
	if r == nil || r.svc == nil || !r.started.Load() {
		return
	}
	if _, err := r.svc.Replay(context.Background()); err != nil {
		r.svc.logger.Warn("dataroot: replay to a loaded plugin failed", "plugin", slug, "error", err)
	}
}

// PluginUnloaded has nothing to forget.
func (r *Replayer) PluginUnloaded(string) {}

// Replay publishes Changed{Reason: replay} for every environment with a root and reports how
// many it published.
func (s *Service) Replay(ctx context.Context) (int, error) {
	rows, err := s.store.ListWithRoot(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing data roots to replay: %w", err)
	}
	n := 0
	for _, row := range rows {
		if row.DataRoot == "" {
			continue
		}
		if !hooks.Publish(s.bus, dr.ChangedEvent, dr.Changed{EnvironmentID: row.EnvironmentID, DataRoot: row.DataRoot, Reason: ChangeReplay}) {
			s.logger.Warn("dataroot: replay event dropped", "env", row.EnvironmentID)
			continue
		}
		n++
	}
	return n, nil
}

// replayModule starts the replayer once the plugin runtime has mounted and loaded the boot
// plugins; without a runtime it still replays, which costs nothing.
func replayModule() module.Module {
	return module.New("dataroot.replay", func(r module.Registrar) error {
		module.Require(r, ReplayerKey)
		module.Optional(r, pluginsc.Key)
		var rep *Replayer
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			rep, err = module.Get(s, ReplayerKey)
			return err
		})
		r.OnStart(func(ctx context.Context) error {
			if err := rep.Start(ctx); err != nil && rep.svc != nil {
				// A missed replay is repaired by the next root change or restart; it must not stop boot.
				rep.svc.logger.Error("dataroot: start-up replay failed", "error", err)
			}
			return nil
		})
		return nil
	})
}
