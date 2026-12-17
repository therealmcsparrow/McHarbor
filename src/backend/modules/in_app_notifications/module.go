// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module: it mounts the inbox routes and provides the per-user notifier,
// so another module can reach one user's inbox without importing this package.
func init() {
	module.Register(module.New("in_app_notifications", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, usernotice.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			Mount(app) //nolint:contextcheck // the item-key backfill Mount starts is a bounded pass with its own timeout, which must outlive the boot ctx
			return module.Set(s, usernotice.Key, NewService(app.DB).UserNotifier())
		})
		return nil
	}))
}
