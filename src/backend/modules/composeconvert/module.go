// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"context"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it deploys the converted stack through the stacks contract.
func init() {
	module.Register(module.New("composeconvert", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, stacksc.ComposeKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			deployer := module.Need(s, stacksc.ComposeKey, &err)
			if err != nil {
				return err
			}
			Mount(app, deployer)
			return nil
		})
		return nil
	}))
}
