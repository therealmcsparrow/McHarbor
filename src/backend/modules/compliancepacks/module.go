// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliancepacks

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// SBOMKey names the SBOM coverage reader; the composition root supplies the scans one.
var SBOMKey = module.NewKey[SBOMCoverage]("compliancepacks.sbom")

func init() {
	module.Register(module.New("compliancepacks", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, SBOMKey)
		module.Require(r, coordc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			sbom := module.Need(s, SBOMKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			Mount(app, sbom, coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
