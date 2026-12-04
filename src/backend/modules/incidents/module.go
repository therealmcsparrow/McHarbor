// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import (
	"context"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	explainc "github.com/therealmcsparrow/mcharbor/core/contracts/explain"
	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers incidents and its engine (detection, evidence, narration through the
// default model, resolution), which runs on the elected node. It provides the evidence
// assembler inline Explain reuses and the incident feed public status pages read.
func init() {
	module.Register(module.New("incidents", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, aimodelc.NarratorKey)
		module.Require(r, coordc.Key)
		module.Provide(r, explainc.Key)
		module.Provide(r, spc.Key)
		var engine *Engine
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			model := module.Need(s, aimodelc.NarratorKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			if err := module.Set(s, explainc.Key, NewExplainEvidence(app.DB, app.DockerPool)); err != nil {
				return err
			}
			if err := module.Set(s, spc.Key, NewStatusPageSource(app.DB)); err != nil {
				return err
			}
			engine = Mount(app, model, coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			engine.Start(context.WithoutCancel(boot))
			return nil
		})
		r.OnStop(func(context.Context) error {
			engine.Stop()
			return nil
		})
		return nil
	}))
}
