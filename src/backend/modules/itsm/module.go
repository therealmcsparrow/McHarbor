// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package itsm

import (
	"context"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	corenotify "github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ServiceKey names the ITSM service, for maintenance change tickets and the workflow ITSM
// node; AckHookKey names what an acknowledgement in the ITSM tells the alert engine, which
// the composition root supplies so neither module imports the other.
var (
	ServiceKey = module.NewKey[*Service]("itsm.service")
	AckHookKey = module.NewKey[func(stateKey string)]("itsm.ack_hook")
)

// init registers the ITSM ticket lifecycle: alerts routed to incident-capable channels
// become tickets through a durable outbox, and the ITSM reports back by webhook or poll.
// Its channel clients are plugins, so it mounts with the loaded runtime, and it takes over
// the incident route the alert engine was started with.
func init() {
	module.Register(module.New("itsm", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, alertingc.IncidentKey)
		module.Require(r, AckHookKey)
		module.Require(r, coordc.Key)
		module.Provide(r, ServiceKey)
		var (
			svc   *Service
			coord coordc.Leader
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			route := module.Need(s, alertingc.IncidentKey, &err)
			ack := module.Need(s, AckHookKey, &err)
			coord = module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			svc = NewService(app.DB, corenotify.NewDispatcher(app.DB, app.Encryption, coresecrets.NewChannelLinkResolver(app.DB, app.Encryption), runtime), app.Encryption, app.Logger,
				WithBus(r.Hooks()), WithAcknowledgedHook(ack))
			Mount(app, svc)
			route.Provide(svc)
			return module.Set(s, ServiceKey, svc)
		})
		r.OnStart(func(boot context.Context) error {
			svc.Start(context.WithoutCancel(boot), coord)
			return nil
		})
		r.OnStop(func(context.Context) error {
			svc.Stop()
			return nil
		})
		return nil
	}))
}
