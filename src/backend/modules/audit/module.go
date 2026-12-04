// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package audit

import (
	"context"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coreSettings "github.com/therealmcsparrow/mcharbor/core/settings"
)

// LoggingKey names the forwarding worker's LoggingService; the composition root starts
// that worker before any module and this module hands it the plugin runtime at mount.
var LoggingKey = module.NewKey[*LoggingService]("audit.logging")

// pruneRole is cluster.RoleAuditPruner, spelled here because this module does not import
// the cluster module.
const pruneRole = "audit-pruner"

// init registers the audit routes (log forwarding transports are plugins, so it mounts with
// the loaded runtime) and the hourly retention prune, which runs on the elected node.
func init() {
	module.Register(module.New("audit", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, LoggingKey)
		module.Require(r, coordc.Key)
		var (
			app    *router.AppDeps
			coord  coordc.Leader
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			logging := module.Need(s, LoggingKey, &err)
			coord = module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			MountWithRuntime(app, runtime, logging)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: ends when OnStop cancels ctx.
			go prune(ctx, app, coord)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}

// prune applies the audit retention setting on startup and every hour after, on the leader only.
func prune(ctx context.Context, app *router.AppDeps, coord coordc.Leader) {
	once := func(when string) {
		if !coord.LeaderOf(ctx, pruneRole) {
			app.Logger.Debug("audit pruner: not leader "+when+"; skipping", "node", app.Config.NodeID)
			return
		}
		retention := coreSettings.ReadRetentionSettingsContext(ctx, app.DB)
		app.AuditLog.PruneContext(ctx, retention.AuditRetentionDays)
	}
	once("on startup")
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			once("this tick")
		}
	}
}
