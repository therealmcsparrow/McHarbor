// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package runbooks

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module and its engine, which runs automated runbooks on the elected node.
func init() {
	module.Register(module.New("runbooks", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		var engine *Engine
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			engine = NewEngine(Mount(app), coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			engine.Start(context.WithoutCancel(boot))
			return nil
		})
		r.OnStop(func(context.Context) error {
			engine.Stop()
			return nil
		})
		return nil
	}))
}
