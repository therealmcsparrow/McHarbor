// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugin_runtime

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ReloadKey and SnapshotsKey name the contribution rescan /reload runs and the host's own
// snapshot drivers; the composition root supplies both.
var (
	ReloadKey    = module.NewKey[func() error]("plugin_runtime.reload")
	SnapshotsKey = module.NewKey[BuiltinSnapshotSpecs]("plugin_runtime.snapshots")
)

// init registers the plugin loader's diagnostic routes; the frontend loader reads them on
// boot, and without them every plugin-contributed surface silently no-ops.
func init() {
	module.Register(module.New("plugin_runtime", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ReloadKey)
		module.Require(r, SnapshotsKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			reload := module.Need(s, ReloadKey, &err)
			snapshots := module.Need(s, SnapshotsKey, &err)
			if err != nil {
				return err
			}
			Mount(app, reload, snapshots)
			return nil
		})
		return nil
	}))
}
