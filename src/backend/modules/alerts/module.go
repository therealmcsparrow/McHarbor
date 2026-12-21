// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; acknowledgements reach ITSM through the incident route the
// composition root builds before the engine starts.
func init() {
	module.Register(module.New("alerts", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, alertingc.IncidentKey)
		module.Optional(r, leakscanc.FindingsKey)
		module.Optional(r, apikeysc.AlertReaderKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			route := module.Need(s, alertingc.IncidentKey, &err)
			if err != nil {
				return err
			}
			if findings, ok := module.Lookup(s, leakscanc.FindingsKey); ok {
				setLeakFindings(findings)
			}
			if keys, ok := module.Lookup(s, apikeysc.AlertReaderKey); ok {
				setAPIKeyReader(keys)
			}
			Mount(app, route) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
