// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// failsafeRole is cluster.RoleEnvironmentFailsafe: the singleton role the cluster status
// reports on, spelled here because this module does not import the cluster module.
const failsafeRole = "environment-failsafe"

// init registers the module. It provides the ephemeral-environment provisioner GitOps
// previews use, and runs two leader-only loops: the agent-conversion failsafe, which
// reverts an environment whose agent never authenticates, and the daily image prune.
func init() {
	module.Register(module.New("environments", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Provide(r, envc.Key)
		var app *router.AppDeps
		var coord coordc.Leader
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			return module.Set[envc.EphemeralProvisioner](s, envc.Key, Mount(app, r.Hooks()))
		})
		cancel := func() {}
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			NewService(app.DB, app.DockerPool, app.AgentPool, app.Encryption).
				StartMigrationFailsafe(ctx, app.Logger, func(ctx context.Context) bool {
					return coord.LeaderOf(ctx, failsafeRole)
				})
			automation := NewAutomationServiceWithCoordinator(app.DB, app.DockerPool, app.Logger, coord, app.Config.NodeID)
			// goroutine lifecycle: Start returns when OnStop cancels ctx.
			go automation.Start(ctx)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}
