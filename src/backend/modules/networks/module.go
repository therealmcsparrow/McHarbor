// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package networks

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/hostinfo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; on a native host it also re-applies host links once,
// 30 seconds after boot, because a reboot of the host drops them.
func init() {
	module.Register(module.New("networks", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, hostinfo.Key)
		var app *router.AppDeps
		var native bool
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			host := module.Need(s, hostinfo.Key, &err)
			if err != nil {
				return err
			}
			native = host.Native
			Mount(app, native)
			return nil
		})
		cancel := func() {}
		r.OnStart(func(boot context.Context) error {
			if !native {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: runs once after a delay, ends when it finishes or OnStop cancels ctx.
			go func() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
				if applied, err := NewService(app.DockerPool, app.AgentPool).ReconcileHostLinks(ctx, ""); err != nil {
					app.Logger.Warn("host links: startup reconcile failed", "error", err)
				} else if applied > 0 {
					app.Logger.Info("host links: re-applied after startup", "count", applied)
				}
			}()
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}
