// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package clock

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the clock drift checker, which runs on the elected node and never in
// demo mode, where it would reach real time servers.
func init() {
	module.Register(module.New("clock", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		var svc *Service
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			svc = NewService(app.DB, app.AuditLog, app.Logger, coord, app.Config.NodeID)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if !coredemo.Active() {
				svc.Start(context.WithoutCancel(boot))
			}
			return nil
		})
		r.OnStop(func(context.Context) error {
			svc.Stop()
			return nil
		})
		return nil
	}))
}
