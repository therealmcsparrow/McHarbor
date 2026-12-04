// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// usagePruneRole is cluster.RoleAPIKeyUsagePruner, spelled here because this module does
// not import the cluster module. It is a role of its own rather than a job inside the audit
// pruner, so telemetry cleanup can neither delay audit cleanup nor be delayed by it.
const usagePruneRole = "api-key-usage-pruner"

// init registers the API key routes and the hourly usage prune, which runs on the elected node.
func init() {
	module.Register(module.New("api_keys", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		var (
			app    *router.AppDeps
			coord  coordc.Leader
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			Mount(app)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: ends when OnStop cancels ctx.
			go pruneUsage(ctx, app, coord)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}

// pruneUsage applies the usage retention on startup and every hour after, on the leader only.
func pruneUsage(ctx context.Context, app *router.AppDeps, coord coordc.Leader) {
	svc := NewService(app.DB, app.RBACService)
	once := func(when string) {
		if !coord.LeaderOf(ctx, usagePruneRole) {
			app.Logger.Debug("api key usage pruner: not leader "+when+"; skipping", "node", app.Config.NodeID)
			return
		}
		result, err := svc.PurgeUsageByRetention(ctx)
		if err != nil {
			app.Logger.Error("api key usage pruner failed", "error", err)
			return
		}
		if result.EventsDeleted > 0 || result.TombstonesDeleted > 0 {
			app.Logger.Info("api key usage pruned", "days", result.RetentionDays,
				"events_deleted", result.EventsDeleted, "tombstones_deleted", result.TombstonesDeleted)
		}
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
