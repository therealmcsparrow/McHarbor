// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"

	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; its adapters are plugins, so it mounts with the loaded runtime.
func init() {
	module.Register(module.New("scans", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			if err != nil {
				return err
			}
			MountWithRuntime(app, runtime) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
