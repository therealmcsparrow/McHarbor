// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"context"

	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// MigratorKey names what moves backup runs between locations; the composition root
// supplies the container backups one.
var MigratorKey = module.NewKey[BackupMigrator]("storage_locations.migrator")

// init registers storage locations; their types are plugins, so it mounts with the runtime.
func init() {
	module.Register(module.New("storage_locations", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, MigratorKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			migrator := module.Need(s, MigratorKey, &err)
			if err != nil {
				return err
			}
			MountWithRuntime(app, migrator, runtime)
			return nil
		})
		return nil
	}))
}
