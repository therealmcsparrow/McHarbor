// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package demo

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/contracts/selfrestart"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers demo mode. Entering, leaving and resetting it change which database the
// next boot opens, so it restarts through the restart contract. In demo mode it starts the
// simulation once the plugin runtime is up (the optional key only orders it after), with
// its agents on the real agent WebSocket handler.
func init() {
	module.Register(module.New("demo", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, selfrestart.Key)
		module.Require(r, agentws.Key)
		module.Optional(r, pluginsc.Key)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			restart := module.Need(s, selfrestart.Key, &err)
			agentWS := module.Need(s, agentws.Key, &err)
			if err != nil {
				return err
			}
			svc := Mount(app, RestarterFunc(restart))
			if !coredemo.Active() {
				return nil
			}
			// A simulation that cannot start leaves demo mode up without it, as before.
			if rt, startErr := Start(ctx, app, app.Logger, agentWS); startErr != nil {
				app.Logger.Error("demo mode could not start its simulation", "error", startErr)
			} else {
				svc.SetRuntime(rt)
			}
			return nil
		})
		return nil
	}))
}
