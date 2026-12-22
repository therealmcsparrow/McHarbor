// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"time"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// usagePruneRole is cluster.RoleAPIKeyUsagePruner, spelled here because this module does
// not import the cluster module. It is a role of its own rather than a job inside the audit
// pruner, so telemetry cleanup can neither delay audit cleanup nor be delayed by it.
const usagePruneRole = "api-key-usage-pruner"

// workloadCheckName is the registry name of this module's workload-key check.
const workloadCheckName = "api_keys.workload_key"

// init registers the API key routes and the hourly usage prune, which runs on the elected node.
func init() {
	module.Register(module.New("api_keys", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Provide(r, apikeysc.AlertReaderKey)
		module.Provide(r, apikeysc.VouchedKeyIssuersKey)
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
			// The Bearer middleware lives in core and never reads this module's columns; it
			// runs the allow-list and parent checks through this registration instead.
			svc := NewService(app.DB, app.RBACService)
			if err := app.RBACService.APIKeyAdmissions().Register(admissionName, svc.Admission(clientIPFor(app))); err != nil {
				return err
			}
			// The only service-principal keys that authenticate: a workload key of an enabled policy, or
			// an approvals-only key of a principal flagged for on-behalf decisions.
			if err := app.RBACService.APIKeyAdmissions().RegisterWorkloadCheck(workloadCheckName, svc.VouchServicePrincipalKey); err != nil {
				return err
			}
			if err := module.Set[apikeysc.VouchedKeyIssuers](s, apikeysc.VouchedKeyIssuersKey, svc); err != nil {
				return err
			}
			// Registered second, so a key refused by its allow-list never costs a body read.
			signer := newRequestSigner(app.DB, app.Encryption, app.AuditLog)
			if err := app.RBACService.APIKeyAdmissions().Register(signingAdmissionName, signer.Admission()); err != nil {
				return err
			}
			return module.Set[apikeysc.AlertReader](s, apikeysc.AlertReaderKey, NewAlertReader(app.DB))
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

// pruneUsage applies the usage retention, deletes exchanged keys expired over 24 hours, spent signature
// nonces and workload-token records past their expiry, on startup and every hour after, on the leader
// only. No step's failure skips another.
func pruneUsage(ctx context.Context, app *router.AppDeps, coord coordc.Leader) {
	svc := NewService(app.DB, app.RBACService)
	once := func(when string) {
		if !coord.LeaderOf(ctx, usagePruneRole) {
			app.Logger.Debug("api key usage pruner: not leader "+when+"; skipping", "node", app.Config.NodeID)
			return
		}
		if purged, err := svc.PurgeSignatureNonces(ctx, time.Now().UTC()); err != nil {
			app.Logger.Error("api key signature nonce purge failed", "error", err)
		} else if purged > 0 {
			app.Logger.Debug("expired signature nonces deleted", "count", purged)
		}
		if purged, err := svc.PurgeEphemeral(ctx, time.Now().UTC()); err != nil {
			app.Logger.Error("api key ephemeral purge failed", "error", err)
		} else if purged > 0 {
			app.Logger.Info("expired exchanged api keys deleted", "count", purged)
		}
		if purged, err := svc.PurgeWorkloadJTIs(ctx, time.Now().UTC()); err != nil {
			app.Logger.Error("workload token replay purge failed", "error", err)
		} else if purged > 0 {
			app.Logger.Info("expired workload token records deleted", "count", purged)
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
