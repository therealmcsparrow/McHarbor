// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package aiexplain

import (
	"context"
	"errors"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
	explainc "github.com/therealmcsparrow/mcharbor/core/contracts/explain"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ErrNarratorUnavailable is a boot failure: the default model the AI-provider module
// provides does not say whether a model is configured, which Explain must know.
var ErrNarratorUnavailable = errors.New("aiexplain: the default AI model does not report availability")

// init registers inline Explain over the incident evidence assembler and the default model.
func init() {
	module.Register(module.New("aiexplain", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, explainc.Key)
		module.Require(r, aimodelc.NarratorKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			evidence := module.Need(s, explainc.Key, &err)
			narrator := module.Need(s, aimodelc.NarratorKey, &err)
			if err != nil {
				return err
			}
			model, ok := narrator.(Model)
			if !ok {
				return ErrNarratorUnavailable
			}
			Mount(app, evidence, model)
			return nil
		})
		return nil
	}))
}
