// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compute_console

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/agentrpc"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// BridgeKey names the one agent-rpc bridge, shared with the plugin runtime so there is a
// single observer of unsolicited guest frames; the composition root supplies it.
var BridgeKey = module.NewKey[*agentrpc.Bridge]("compute_console.bridge")

func init() {
	module.Register(module.New("compute_console", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, BridgeKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			bridge := module.Need(s, BridgeKey, &err)
			if err != nil {
				return err
			}
			Mount(app, bridge) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
