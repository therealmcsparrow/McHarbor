// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ArchiverKey names what archives a removed user's API keys; the composition root supplies
// the api_keys module's service.
var ArchiverKey = module.NewKey[APIKeyArchiver]("users.apikey_archiver")

// init registers the module and the daily sign-in history prune, which runs on the elected node.
func init() {
	module.Register(module.New("users", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ArchiverKey)
		module.Require(r, pushc.Key)
		module.Require(r, coordc.Key)
		var (
			app    *router.AppDeps
			coord  coordc.Leader
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			archiver := module.Need(s, ArchiverKey, &err)
			push := module.Need(s, pushc.Key, &err)
			coord = module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			MountWithAPIKeyArchiver(app, archiver, push)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			svc := NewService(app.DB, app.RBACService, app.AuthService)
			// goroutine lifecycle: ends when OnStop cancels ctx.
			go runSignInRetention(ctx, svc, coord, app.Logger)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}
