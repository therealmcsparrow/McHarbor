// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"

	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; its adapters are plugins, so it mounts with the loaded runtime.
func init() {
	module.Register(module.New("communications", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			if err != nil {
				return err
			}
			MountWithRuntime(app, runtime)
			// The plugin runtime is provided only once the plugins have loaded, so this is
			// the first point where each channel's secret fields are known.
			svc := NewService(app.DB, app.Encryption)
			svc.SetPluginRuntime(runtime)
			if n, err := svc.ConvertReferenceText(ctx); err != nil {
				app.Logger.Error("converting stored secret references in channel configs failed", "error", err)
			} else if n > 0 {
				app.Logger.Info("channel secret references converted into vault links", "channels", n)
			}
			return nil
		})
		return nil
	}))
}
