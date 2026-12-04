// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package debugshell

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the shared debug-shell service's reaper; its routes mount under the
// containers and terminal modules, which reach the same instance through Shared.
func init() {
	module.Register(module.New("debugshell", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		var svc *Service
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			svc = Shared(app)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			svc.Start() //nolint:contextcheck // Start takes no context; OnStop ends what it starts
			return nil
		})
		r.OnStop(func(context.Context) error {
			svc.Stop()
			return nil
		})
		return nil
	}))
}
