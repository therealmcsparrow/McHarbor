// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliance

import (
	"context"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	hac "github.com/therealmcsparrow/mcharbor/core/contracts/ha"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; its HA findings read the cluster and HA contracts.
func init() {
	module.Register(module.New("compliance", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, clusterc.Key)
		module.Require(r, hac.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			cluster := module.Need(s, clusterc.Key, &err)
			ha := module.Need(s, hac.Key, &err)
			if err != nil {
				return err
			}
			Mount(app, cluster, ha)
			return nil
		})
		return nil
	}))
}
