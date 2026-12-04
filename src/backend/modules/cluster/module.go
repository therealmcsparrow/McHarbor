// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ServiceKey and HAKey name the cluster service and HA controller the composition root
// builds before any module, because the coordinator-run jobs it starts first report to them.
var (
	ServiceKey = module.NewKey[*Service]("cluster.service")
	HAKey      = module.NewKey[*HAController]("cluster.ha")
)

// init registers the cluster routes and the standby gate.
func init() {
	module.Register(module.New("cluster", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ServiceKey)
		module.Require(r, HAKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			svc := module.Need(s, ServiceKey, &err)
			ha := module.Need(s, HAKey, &err)
			if err != nil {
				return err
			}
			Mount(app, svc, ha)
			return nil
		})
		return nil
	}))
}
