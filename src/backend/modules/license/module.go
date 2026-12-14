// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	appversion "github.com/therealmcsparrow/mcharbor/core/version"
)

// init registers licensing. The instance id must exist before the first request, and the
// usage sampler and the check-in run through the coordinator, so a three-node cluster
// samples once and checks in once instead of looking like three seats.
func init() {
	module.Register(module.New("license", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		var (
			svc    *Service
			coord  *coordinator.Coordinator
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			if err != nil {
				return err
			}
			svc = NewService(app.DB, app.Encryption, app.Logger, appversion.Current())
			svc.SetInstallPing(app.Config.InstallPing)
			svc.SetBuild(appversion.Build())
			if err := svc.EnsureInstallKey(ctx); err != nil {
				// Non-fatal by design: an install with no instance id cannot claim a seat, and
				// that is the only thing it cannot do.
				app.Logger.Error("license: could not establish the instance id", "error", err)
			}
			Mount(app, svc)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: Run returns when OnStop cancels ctx.
			go coord.Run(ctx, "license_sampler", svc.SampleInterval(ctx), svc.Sample)
			if !coredemo.Active() {
				// goroutine lifecycle: as above.
				go coord.Run(ctx, "license_checkin", svc.CheckInInterval(ctx), svc.CheckIn)
				// goroutine lifecycle: as above.
				go coord.Run(ctx, "license_install_ping", PingTick, svc.InstallPing)
			}
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}
