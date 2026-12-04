// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package database

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/selfrestart"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers backend selection and migration; a new database goes into service on
// the next boot, so the module restarts McHarbor through the restart contract.
func init() {
	module.Register(module.New("database", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, selfrestart.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			restart := module.Need(s, selfrestart.Key, &err)
			if err != nil {
				return err
			}
			Mount(app, RestarterFunc(restart))
			return nil
		})
		return nil
	}))
}
