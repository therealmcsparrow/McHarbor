// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hostservices

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/selfhost"
)

// SelfKey names the runner for McHarbor's own host; the composition root supplies the
// system module's, so this module does not import it.
var SelfKey = module.NewKey[selfhost.Runner]("hostservices.self")

func init() {
	module.Register(module.New("hostservices", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, SelfKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			self := module.Need(s, SelfKey, &err)
			if err != nil {
				return err
			}
			Mount(app, self)
			return nil
		})
		return nil
	}))
}
