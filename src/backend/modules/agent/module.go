// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ClassifierKey and IngesterKey name the offline replay collaborators; the composition
// root supplies the activity and metrics implementations, so neither module is imported.
var (
	ClassifierKey = module.NewKey[OfflineEventClassifier]("agent.offline_classifier")
	IngesterKey   = module.NewKey[OfflineMetricsIngester]("agent.offline_ingester")
)

func init() { module.Register(module.New("agent", register)) }

// register mounts the agent routes, provides the WebSocket handler demo mode serves its
// simulated agents on, and runs the ping loop that marks silent agents disconnected.
func register(r module.Registrar) error {
	module.Require(r, router.AppKey)
	module.Require(r, ClassifierKey)
	module.Require(r, IngesterKey)
	module.Provide(r, agentws.Key)
	var app *router.AppDeps
	r.OnMount(func(_ context.Context, s *module.Scope) error {
		var err error
		app = module.Need(s, router.AppKey, &err)
		classifier := module.Need(s, ClassifierKey, &err)
		ingester := module.Need(s, IngesterKey, &err)
		if err != nil {
			return err
		}
		return module.Set(s, agentws.Key, MountWithOfflineBridges(app, classifier, ingester, r.Hooks()))
	})
	var cancel context.CancelFunc = func() {}
	r.OnStart(func(boot context.Context) error {
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
		// goroutine lifecycle: ends when OnStop cancels ctx.
		go app.AgentPool.StartPingLoop(ctx, app.DB)
		return nil
	})
	r.OnStop(func(context.Context) error {
		cancel()
		return nil
	})
	return nil
}
