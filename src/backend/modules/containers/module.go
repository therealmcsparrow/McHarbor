// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module: it needs the shared AppDeps and takes the data-root resolver when
// the dataroot module is linked, so without it container creates behave exactly as before.
func init() {
	module.Register(module.New("containers", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, dr.Key)
		module.Provide(r, dr.ContainersParticipantKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			res, _ := module.Lookup(s, dr.Key)
			MountWithDataRoot(app, res)
			return module.Set(s, dr.ContainersParticipantKey, newParticipantService(app, res))
		})
		return nil
	}))
}

// newParticipantService builds the service a data-root move recreates through, configured as
// the handler's is: the same pinned values and data root, so a move keeps every recreate guard.
func newParticipantService(app *router.AppDeps, res dr.Resolver) dr.Participant {
	svc := NewService(app.DockerPool, app.DB, app.Config.DataDir, app.Encryption)
	svc.SetPinnedSecrets(pinnedSecrets(app))
	svc.SetDataRoot(res)
	return NewDataRootParticipant(svc)
}
