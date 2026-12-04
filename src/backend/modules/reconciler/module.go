// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ResponderKey and RemotesKey name the drift responder the loop already runs on (one
// path for approvals and enforcement) and the git reader for remote desired state; the
// composition root supplies both.
var (
	ResponderKey = module.NewKey[*Responder]("reconciler.responder")
	RemotesKey   = module.NewKey[RemoteAccessor]("reconciler.remotes")
)

func init() {
	module.Register(module.New("reconciler", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ResponderKey)
		module.Require(r, RemotesKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			responder := module.Need(s, ResponderKey, &err)
			remotes := module.Need(s, RemotesKey, &err)
			if err != nil {
				return err
			}
			MountWith(app, responder, remotes) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		return nil
	}))
}
