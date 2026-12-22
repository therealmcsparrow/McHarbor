// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"

	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	sealedc "github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ServiceKey and RecreatorKey name the backup service the scheduler already runs on (so
// the routes and the scheduler share one) and the container recreator a config restore
// uses; the composition root supplies both.
var (
	ServiceKey   = module.NewKey[*Service]("container_backups.service")
	RecreatorKey = module.NewKey[ContainerRecreator]("container_backups.recreator")
)

// init registers container backups; uploads go through storage-adapter plugins, so it
// mounts with the loaded runtime.
func init() {
	module.Register(module.New("container_backups", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, ServiceKey)
		module.Require(r, RecreatorKey)
		module.Optional(r, sealedc.Key)
		module.Provide(r, backupc.PlanLookupKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			svc := module.Need(s, ServiceKey, &err)
			recreator := module.Need(s, RecreatorKey, &err)
			if err != nil {
				return err
			}
			// Without the secrets module there is no backup key, so sealed volumes cannot be included.
			if p, ok := module.Lookup(s, sealedc.Key); ok {
				svc.SetSealedSecrets(p)
			}
			if err := module.Set(s, backupc.PlanLookupKey, NewPlanLookup(app.DB)); err != nil {
				return err
			}
			MountWithRuntime(app, runtime, recreator, svc) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
