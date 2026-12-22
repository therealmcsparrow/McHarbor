// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"

	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; the login flow verifies second factors through the mfa
// module's contracts, so it mounts after that module, and tells a user about a sign-in from a
// new location through the in-app notifier when that module is linked. It provides the sign-in
// recorder every other sign-in path (SSO, plugins) reports through.
func init() {
	module.Register(module.New("auth", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, mfac.Key)
		module.Require(r, mfac.EnrollmentKey)
		module.Optional(r, usernotice.Key)
		module.Provide(r, signin.Key)
		module.Provide(r, signin.PasskeyKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			verifier := module.Need(s, mfac.Key, &err)
			enrollment := module.Need(s, mfac.EnrollmentKey, &err)
			if err != nil {
				return err
			}
			notices, _ := module.Lookup(s, usernotice.Key)
			MountWithNotices(app, verifier, enrollment, notices)
			if err := module.Set(s, signin.PasskeyKey, newPasskeyHost(app, notices)); err != nil {
				return err
			}
			return module.Set(s, signin.Key, signin.Recorder(NewSignInRecorder(app, notices)))
		})
		return nil
	}))
}
