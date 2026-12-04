// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Setup is the configuration-as-code wiring: the readers plans check against and one Kind
// per exported resource type, each over its owning module's service.
type Setup struct {
	Options Options
	Kinds   []Kind
}

// SetupKey names the setup; the composition root builds it over the owning modules.
var SetupKey = module.NewKey[Setup]("configsync.setup")

func init() {
	module.Register(module.New("configsync", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, SetupKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			setup := module.Need(s, SetupKey, &err)
			if err != nil {
				return err
			}
			MountWithOptions(app, setup.Options, setup.Kinds...) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
