// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/modules/appstore/plugins"
)

// ServiceKey and PluginStoreKey name the app store service (installing through the stacks
// module, scanning through the scans module) and the plugin store handler; the composition
// root builds both, the plugin store together with the plugin runtime it feeds.
var (
	ServiceKey     = module.NewKey[*Service]("appstore.service")
	PluginStoreKey = module.NewKey[*plugins.Handler]("appstore.plugin_store")
)

func init() {
	module.Register(module.New("appstore", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ServiceKey)
		module.Require(r, PluginStoreKey)
		module.Optional(r, dr.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			svc := module.Need(s, ServiceKey, &err)
			store := module.Need(s, PluginStoreKey, &err)
			if err != nil {
				return err
			}
			if res, ok := module.Lookup(s, dr.Key); ok {
				svc.SetDataRoot(res)
			}
			MountWithService(app, svc) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			MountPlugins(app, store)
			return nil
		})
		return nil
	}))
}
