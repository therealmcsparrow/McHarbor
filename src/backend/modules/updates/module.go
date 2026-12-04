// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// RunnerDeps is what the container update runner reaches across modules: the containers
// it may update and the scanner engine its vulnerability gate asks.
type RunnerDeps struct {
	Targets UpdateTargets
	Scanner ImageScanner
}

// BinariesKey and RunnerKey name the agent binaries and the runner's collaborators; the
// composition root supplies them, the scanner only once the plugin runtime has loaded it.
var (
	BinariesKey = module.NewKey[AgentBinaries]("updates.binaries")
	RunnerKey   = module.NewKey[RunnerDeps]("updates.runner")
)

// init registers the module and its container update runner; an image pull anywhere
// queues a scoped check, so the schedule is only the fallback.
func init() {
	module.Register(module.New("updates", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, BinariesKey)
		module.Require(r, coordc.Key)
		module.Require(r, RunnerKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			bins := module.Need(s, BinariesKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			deps := module.Need(s, RunnerKey, &err)
			if err != nil {
				return err
			}
			h := Mount(app, bins, coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			if err := SubscribeEnvironmentScope(r.Hooks(), app.DB, func(msg string, err error) { app.Logger.Error(msg, "error", err) }); err != nil {
				app.Logger.Error("failed to subscribe update webhook scopes to environment events", "error", err)
			}
			if runner := AttachContainerRunner(app, h, coord, deps.Targets, deps.Scanner); runner != nil { //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
				if err := SubscribeImagePulls(r.Hooks(), runner); err != nil {
					app.Logger.Error("failed to subscribe update checks to image pulls", "error", err)
				}
			}
			return nil
		})
		return nil
	}))
}
