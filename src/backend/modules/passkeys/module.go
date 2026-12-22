// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package passkeys lets a user sign in with a passkey instead of a password, and confirm a sensitive action
// with one. The credential checks live here; sessions, lockout and audit of a sign-in stay with the auth
// module, reached through its signin.PasskeyHost contract.
package passkeys

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func init() {
	module.Register(module.New("passkeys", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, signin.PasskeyKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			host := module.Need(s, signin.PasskeyKey, &err)
			if err != nil {
				return err
			}
			Mount(app, NewHandler(app, NewService(app.DB), host))
			return nil
		})
		return nil
	}))
}
