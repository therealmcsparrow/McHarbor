// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package health

import (
	"context"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/contracts/hostinfo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the public probes; they name this node through the cluster contract.
func init() {
	module.Register(module.New("health", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, clusterc.Key)
		module.Require(r, hostinfo.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			cluster := module.Need(s, clusterc.Key, &err)
			host := module.Need(s, hostinfo.Key, &err)
			if err != nil {
				return err
			}
			Mount(app, cluster, Host{Native: host.Native, SelfUpdate: host.SelfUpdate})
			return nil
		})
		return nil
	}))
}
