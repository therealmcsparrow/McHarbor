// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogs

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ServiceKey names the per-kind catalog registry, seeded before any store resolves its
// sources from it; the plugin installer re-projects plugin catalogs through it.
var ServiceKey = module.NewKey[*Service]("catalogs.service")

func init() {
	module.Register(module.New("catalogs", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, ServiceKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			Mount(app)
			svc := NewService(app.DB, app.Config.PluginCatalogRoot, app.Config.ThemeCatalogRoot)
			if err := svc.SeedDefaults(app.ContextOrBackground()); err != nil { //nolint:contextcheck // seeding runs under app's background context, as it did before the module host
				app.Logger.Error("seed default catalogs failed", "error", err)
			}
			return module.Set(s, ServiceKey, svc)
		})
		return nil
	}))
}
