// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package availability records how long containers, environments and plugin subjects
// spent up, degraded, down or unknown, and answers uptime and timeline questions over it.
package availability

import (
	"context"
	"fmt"

	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// reconcileJob is the coordinator lease of the reconcile; its holder also records plugin reports.
const reconcileJob = "availability_reconcile"

// agentOwnerOf reads agent leases from the node link; on a node without one (a single
// node) there is no lease to read and every agent connected anywhere is connected here.
func agentOwnerOf(link *nodelink.Link) (AgentOwner, string) {
	if link == nil || link.Owners() == nil {
		return nil, ""
	}
	owners := link.Owners()
	return func(ctx context.Context, envID string) (string, bool, error) {
		o, held, err := owners.Owner(ctx, envID)
		return o.NodeID, held, err
	}, owners.NodeID()
}

// init registers the module. Spans come from three feeds: container.status_changed on the
// bus, a leader-only reconcile tick, and plugins through the recorder this module provides.
func init() {
	module.Register(module.New("availability", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		module.Provide(r, availabilityc.RecorderKey)
		module.Provide(r, readc.ReaderKey)
		var (
			svc    *Service
			rec    *Reconciler
			coord  *coordinator.Coordinator
			unsub                     = func() {}
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			if err != nil {
				return err
			}
			svc = NewService(app.DB)
			owner, nodeID := agentOwnerOf(app.NodeLink)
			rec = NewReconciler(svc, app.DockerPool, plugincaps.Default, owner, nodeID, app.Logger)
			leader := func() bool { return coord.Holds(reconcileJob) }
			if err := module.Set(s, availabilityc.RecorderKey, availabilityc.PluginRecorder(NewPluginBridge(svc.Store(), plugincaps.Default, leader))); err != nil {
				return err
			}
			if err := module.Set(s, readc.ReaderKey, readc.Reader(NewReader(svc))); err != nil {
				return err
			}
			if bus := r.Hooks(); bus != nil {
				stop, err := hooks.Subscribe(bus, containersc.StatusChangedEvent, containerEventHandler(svc.Store(), app.Logger))
				if err != nil {
					return fmt.Errorf("subscribing to %s: %w", containersc.StatusChangedEvent.Name(), err)
				}
				unsub = stop
			}
			Mount(app, NewHandler(svc, plugincaps.Default, app.RBACService.DenyAware(), app.AuditLog, app.Logger))
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			RepairOnStart(ctx, svc, rec.logger)
			// goroutine lifecycle: Run returns when OnStop cancels ctx.
			go coord.Run(ctx, reconcileJob, TickInterval, rec.Tick)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			unsub()
			return nil
		})
		return nil
	}))
}
