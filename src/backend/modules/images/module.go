// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// cleanupLeaderName is the coordinator lease that picks which node runs scheduled cleanups.
const cleanupLeaderName = "image-cleanup-runner"

// init registers the module: its routes at mount and the scheduled cleanup runner for the
// life of the process, started at boot and joined at shutdown.
func init() {
	module.Register(module.New("images", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		var (
			runner *ScheduleRunner
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			Mount(app)
			var recorder auditRecorder
			if app.AuditLog != nil {
				recorder = app.AuditLog
			}
			runner = NewScheduleRunner(NewScheduleStore(app.DB), NewService(app.DockerPool), recorder,
				func(ctx context.Context) bool { return coord.LeaderOf(ctx, cleanupLeaderName) }, app.Logger)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var life context.Context
			life, cancel = context.WithCancel(context.WithoutCancel(boot))
			runner.Start(life)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			if runner != nil {
				runner.Wait()
			}
			return nil
		})
		return nil
	}))
}
