// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// HostKey names how this process exits for a native restart and which node runs host
// updates; the composition root supplies it, because only it owns the process.
var HostKey = module.NewKey[Host]("system.host")

func init() {
	module.Register(module.New("system", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, HostKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			host := module.Need(s, HostKey, &err)
			if err != nil {
				return err
			}
			Mount(app, host) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
