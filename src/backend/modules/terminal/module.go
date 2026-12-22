// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"context"

	sealedc "github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module: it needs the shared AppDeps and takes the sealed-secrets port when the
// secrets module is linked; without it a root shell on a sealed container is refused.
func init() {
	module.Register(module.New("terminal", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, sealedc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			sealed, _ := module.Lookup(s, sealedc.Key)
			Mount(app, sealed)
			return nil
		})
		return nil
	}))
}
