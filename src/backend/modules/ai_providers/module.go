// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"context"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the AI connection module and provides the chat resolver and the default
// model the assistant, the incident narrator and inline Explain use; both read the loaded
// plugin runtime, where the model providers live.
func init() {
	module.Register(module.New("ai_providers", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Provide(r, aimodelc.Key)
		module.Provide(r, aimodelc.NarratorKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			if err != nil {
				return err
			}
			Mount(app)
			if err := module.Set(s, aimodelc.Key, NewResolver(app.DB, app.Encryption, runtime)); err != nil {
				return err
			}
			return module.Set[aimodelc.Narrator](s, aimodelc.NarratorKey, NewDefaultModel(app.DB, app.Encryption, runtime))
		})
		return nil
	}))
}
