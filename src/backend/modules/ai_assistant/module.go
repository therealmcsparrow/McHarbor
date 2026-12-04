// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"context"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ToolsKey names the tool bundle over the other modules' services; the composition root
// builds it once the plugin runtime has loaded.
var ToolsKey = module.NewKey[*ServiceBundle]("ai_assistant.tools")

// init registers the assistant; chat routing resolves through the AI-provider contract.
func init() {
	module.Register(module.New("ai_assistant", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, ToolsKey)
		module.Require(r, aimodelc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			tools := module.Need(s, ToolsKey, &err)
			providers := module.Need(s, aimodelc.Key, &err)
			if err != nil {
				return err
			}
			WireTools(app, tools)
			MountWithProviders(app, providers, NewDockerEnvProvider(app.DockerPool))
			return nil
		})
		return nil
	}))
}
