// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package stacksleep is scale-to-zero for stacks served through an ingress plugin: a stack with no
// requests for a set time is stopped and its routes are parked behind McHarbor's wake handler, which
// starts the stack again on the next request and gives the routes back.
package stacksleep

import (
	"context"
	"os"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// loopJob is the coordinator lease of the idle loop: whichever node holds it is the only one that
// puts stacks to sleep.
const loopJob = "stack_sleep_loop"

// wakeURLEnv names the environment variable a policy's empty wake address falls back to.
const wakeURLEnv = "MCHARBOR_WAKE_URL"

// guardFirst is how long after start the guard is first armed (the plugins load after the modules), and
// guardEvery how often it is re-armed from what Docker reports.
const (
	guardFirst = 15 * time.Second
	guardEvery = 5 * time.Minute
)

// guardLoop re-arms the wake guard at start and then periodically, until ctx is cancelled.
func guardLoop(ctx context.Context, ctrl *Controller) {
	t := time.NewTimer(guardFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			ctrl.RefreshGuard(ctx)
			t.Reset(guardEvery)
		}
	}
}

// init registers the module. It stops and starts stacks through the stacks contract and reads request
// counts and parks routes through whichever loaded plugin declares both ingress-metrics and
// ingress-sleep. Demo mode runs no loop.
func init() {
	module.Register(module.New("stacksleep", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		module.Require(r, stacksc.ScalerKey)
		module.Require(r, stacksc.SleeperKey)
		var (
			ctrl   *Controller
			coord  *coordinator.Coordinator
			cancel context.CancelFunc = func() {}
			guard                     = NewWakeGuard()
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			scaler := module.Need(s, stacksc.ScalerKey, &err)
			sleeper := module.Need(s, stacksc.SleeperKey, &err)
			if err != nil {
				return err
			}
			st := &store{db: app.DB}
			var ingress Ingress
			if app.PluginRoutes != nil {
				ingress = NewPluginIngress(app.PluginRoutes, plugincaps.Default.IngressMetrics, plugincaps.Default.IngressSleep, app.AuthService)
			}
			ctrl = NewController(Deps{Store: st, Stacks: scaler, Sleeper: sleeper, Ingress: ingress, Audit: app.AuditLog, Log: app.Logger,
				Leader: func() bool { return coord.Holds(loopJob) }, Guard: guard})
			// Only the wake route answers on McHarbor's wake-network addresses.
			app.RegisterEdgeMiddleware(guard.Middleware)
			defaultWake, wErr := NormalizeWakeURL(os.Getenv(wakeURLEnv))
			if wErr != nil {
				defaultWake = ""
				if os.Getenv(wakeURLEnv) != "" {
					app.Logger.Warn("stacksleep: " + wakeURLEnv + " is not a plain http(s) base URL and is ignored")
				}
			}
			svc := NewService(st, scaler, ingress, ctrl, defaultWake)
			Mount(app, NewHandler(svc, app.AuditLog, app.Logger), NewWakeHandler(st, ctrl, app.ClientKey))
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if demo.Active() {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: Run returns when OnStop cancels ctx.
			go coord.Run(ctx, loopJob, TickInterval, ctrl.Tick)
			// Every node guards its own addresses, so this loop runs on all of them, not just the leader.
			// goroutine lifecycle: guardLoop returns when OnStop cancels ctx.
			go guardLoop(ctx, ctrl)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}
