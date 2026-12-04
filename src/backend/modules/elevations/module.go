// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package elevations

import (
	"context"

	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it notifies approvers through the push contract.
func init() {
	module.Register(module.New("elevations", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pushc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			push := module.Need(s, pushc.Key, &err)
			if err != nil {
				return err
			}
			Mount(app, push)
			return nil
		})
		return nil
	}))
}
