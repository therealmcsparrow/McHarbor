// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// EmitterKey and GatesKey name the ITSM service change tickets open through and the gate
// setters of the modules maintenance pauses (alerts, auto-heal, updates); the composition
// root supplies both, so none of those modules imports this one.
var (
	EmitterKey = module.NewKey[TicketEmitter]("maintenance.emitter")
	GatesKey   = module.NewKey[[]func(maintc.Gate)]("maintenance.gates")
)

func init() {
	module.Register(module.New("maintenance", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, EmitterKey)
		module.Require(r, GatesKey)
		module.Provide(r, maintc.SwitchKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			emitter := module.Need(s, EmitterKey, &err)
			gates := module.Need(s, GatesKey, &err)
			if err != nil {
				return err
			}
			svc := Mount(app) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			Wire(svc, app.DB, emitter, app.RBACService, gates...)
			return module.Set(s, maintc.SwitchKey, NewSwitch(svc))
		})
		return nil
	}))
}
