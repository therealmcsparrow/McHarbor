// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package push

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ServiceKey names the web push service the composition root builds before any module,
// because alert delivery subscribes to it before the first alert can fire.
var ServiceKey = module.NewKey[*Service]("push.service")

func init() {
	module.Register(module.New("push", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ServiceKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			svc := module.Need(s, ServiceKey, &err)
			if err != nil {
				return err
			}
			Mount(app, svc)
			return nil
		})
		return nil
	}))
}
