// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers public status pages; they read container health history directly and
// incidents through the status-page contract, and serve custom hostnames. Their cache
// invalidation reaches the other cluster nodes on the host bus.
func init() {
	module.Register(module.New("statuspages", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, spc.Key)
		module.Optional(r, readc.ReaderKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			incidents := module.Need(s, spc.Key, &err)
			if err != nil {
				return err
			}
			dir := NewSourceDirectory(plugincaps.Default)
			svc := Mount(app, NewUptimeHealth(app.DB), incidents, NewRBACAccess(app.RBACService, dir))
			if reader, ok := module.Lookup(s, readc.ReaderKey); ok && reader != nil {
				svc.UsePluginSources(dir, reader)
			}
			AttachHostnames(app, svc, NewSelfUpstream(app.DockerPool, app.Config.Port))
			return svc.SubscribeClusterInvalidation(r.Hooks())
		})
		return nil
	}))
}
