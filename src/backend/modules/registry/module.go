// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"

	regc "github.com/therealmcsparrow/mcharbor/core/contracts/registries"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it mounts the registry routes and offers the registry creator the
// importer brings Portainer registries across through.
func init() {
	module.Register(module.New("registry", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, regc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			Mount(app)
			svc := NewService(app.DB, app.Encryption)
			if app.RBACService != nil {
				svc.WithAuthorizer(app.RBACService.DenyAware())
			}
			return module.Set(s, regc.Key, NewCreator(svc))
		})
		return nil
	}))
}
