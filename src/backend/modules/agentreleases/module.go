// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agentreleases

import (
	"context"

	agentreleasec "github.com/therealmcsparrow/mcharbor/core/contracts/agentrelease"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ReleaseSinkKey names where the current release target is handed: the agent module's
// setter, supplied by the composition root so neither module imports the other.
var ReleaseSinkKey = module.NewKey[func(func() agentreleasec.Target)]("agentreleases.sink")

func init() {
	module.Register(module.New("agentreleases", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ReleaseSinkKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			sink := module.Need(s, ReleaseSinkKey, &err)
			if err != nil {
				return err
			}
			Wire(app, sink) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
