// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// RuntimesKey and BridgeKey name the node runtimes other modules provide and the bridge
// plugins fire triggers through. The composition root builds the runtimes and creates the
// bridge empty, before the plugin runtime; this module attaches the trigger service to it.
var (
	RuntimesKey = module.NewKey[Runtimes]("workflows.runtimes")
	BridgeKey   = module.NewKey[*PluginWorkflowBridge]("workflows.plugin_bridge")
)

// init registers workflows and the trigger service, which listens for Docker events and
// for ITSM status changes. It needs the plugin runtime for plugin nodes and notifications.
func init() {
	module.Register(module.New("workflows", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, coordc.Key)
		module.Require(r, RuntimesKey)
		module.Require(r, BridgeKey)
		module.Provide(r, wfc.Key)
		var (
			app     *router.AppDeps
			trigger *TriggerService
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			runtimes := module.Need(s, RuntimesKey, &err)
			bridge := module.Need(s, BridgeKey, &err)
			if err != nil {
				return err
			}
			trigger = NewTriggerService(app, nil, coord)
			MountWithTriggerService(app, trigger, runtimes)
			bridge.Attach(trigger)
			if err := module.Set[wfc.Runner](s, wfc.Key, NewHookRunner(trigger)); err != nil {
				return err
			}
			return nil
		})
		r.OnStart(func(context.Context) error {
			// Node references stored before saves were checked are recorded once, before any trigger
			// runs; a seed another node holds or one that fails is retried for the app's lifetime.
			trigger.service.StartSecretReferenceSeed(app.ContextOrBackground(), app.AuditLog) //nolint:contextcheck // the retries outlive boot
			if err := SubscribeITSMStatus(r.Hooks(), trigger, app.Logger); err != nil {
				app.Logger.Error("failed to subscribe the ITSM status trigger", "error", err)
			}
			if err := SubscribeStackDeploy(r.Hooks(), trigger, app.Logger); err != nil {
				app.Logger.Error("failed to subscribe the stack deploy trigger", "error", err)
			}
			trigger.Start() //nolint:contextcheck // Start takes no context; OnStop ends what it starts
			return nil
		})
		r.OnStop(func(context.Context) error {
			trigger.Stop()
			return nil
		})
		return nil
	}))
}
