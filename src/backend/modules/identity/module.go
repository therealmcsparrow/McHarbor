// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"

	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; its adapters are plugins, so it mounts with the loaded runtime, and
// it reports SSO sign-ins to the auth module's recorder when that module is linked.
func init() {
	module.Register(module.New("identity", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Optional(r, signin.Key)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			if err != nil {
				return err
			}
			signIns, _ := module.Lookup(s, signin.Key)
			MountWithSignIns(app, runtime, signIns)
			// The plugin runtime is provided only once the plugins have loaded, so this is
			// the first point where each provider's secret fields are known.
			var rt *pluginruntime.Runtime
			if loaded, ok := runtime.(*pluginruntime.Runtime); ok {
				rt = loaded
			}
			if n, err := NewService(app.DB, app.Encryption, app.AuthService, rt).ConvertReferenceText(ctx); err != nil {
				app.Logger.Error("converting stored secret references in identity provider configs failed", "error", err)
			} else if n > 0 {
				app.Logger.Info("identity provider secret references converted into vault links", "providers", n)
			}
			return nil
		})
		return nil
	}))
}
