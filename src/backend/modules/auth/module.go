// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"

	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; the login flow verifies second factors through the mfa
// module's contracts, so it mounts after that module.
func init() {
	module.Register(module.New("auth", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, mfac.Key)
		module.Require(r, mfac.EnrollmentKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			verifier := module.Need(s, mfac.Key, &err)
			enrollment := module.Need(s, mfac.EnrollmentKey, &err)
			if err != nil {
				return err
			}
			MountWithMFA(app, verifier, enrollment)
			return nil
		})
		return nil
	}))
}
