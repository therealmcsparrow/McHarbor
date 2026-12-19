// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"fmt"

	metricsc "github.com/therealmcsparrow/mcharbor/core/contracts/metrics"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// loopJob is the coordinator lease of the loop: whichever node holds it is the only one that scales.
const loopJob = "autoscaler_loop"

// init registers the module. The loop scales through the stacks contract, reads CPU and memory
// through the metrics contract when that module is present, and reads a request rate from any
// loaded plugin that declares ingress-metrics. Demo mode runs no loop.
func init() {
	module.Register(module.New("autoscaler", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		module.Require(r, stacksc.ScalerKey)
		module.Optional(r, metricsc.SamplerKey)
		var (
			engine *Engine
			coord  *coordinator.Coordinator
			cancel context.CancelFunc = func() {}
			unsub                     = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			scaler := module.Need(s, stacksc.ScalerKey, &err)
			if err != nil {
				return err
			}
			sampler, _ := module.Lookup(s, metricsc.SamplerKey)
			st := &store{db: app.DB}
			var ingress IngressReader
			if app.PluginRoutes != nil {
				ingress = NewPluginIngress(app.PluginRoutes, plugincaps.Default.IngressMetrics, app.AuthService)
			}
			engine = NewEngine(EngineDeps{
				Store: st, Scaler: scaler, Sampler: sampler, Ingress: ingress,
				Replicas: dockerReplicas{pool: app.DockerPool}, Audit: app.AuditLog, Log: app.Logger,
				Leader: func() bool { return coord.Holds(loopJob) },
			})
			Mount(app, NewHandler(app, NewService(st, scaler, ingress, engine.Forget, app.Logger)))
			// A deploy recreates the containers; re-register the replicas with the proxy at once
			// instead of leaving it without a member until the next tick.
			if bus := r.Hooks(); bus != nil {
				stop, err := hooks.Subscribe(bus, stacksc.DeployedEvent, engine.OnDeployed)
				if err != nil {
					return fmt.Errorf("subscribing to %s: %w", stacksc.DeployedEvent.Name(), err)
				}
				// Scale-to-zero pauses a sleeping stack's policies and has the minimum restored on wake.
				stopSlept, err := hooks.Subscribe(bus, stacksc.SleptEvent, engine.OnSlept)
				if err != nil {
					stop()
					return fmt.Errorf("subscribing to %s: %w", stacksc.SleptEvent.Name(), err)
				}
				stopWoke, err := hooks.Subscribe(bus, stacksc.WokeEvent, engine.OnWoke)
				if err != nil {
					stop()
					stopSlept()
					return fmt.Errorf("subscribing to %s: %w", stacksc.WokeEvent.Name(), err)
				}
				unsub = func() { stop(); stopSlept(); stopWoke() }
			}
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if demo.Active() {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: Run returns when OnStop cancels ctx.
			go coord.Run(ctx, loopJob, TickInterval, engine.Tick)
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
