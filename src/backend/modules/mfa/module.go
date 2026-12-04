// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package mfa

import (
	"context"

	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module: its routes and session gate, plus the second-factor verifier
// and enrolment policy the login flow and the plugin runtime read.
func init() {
	module.Register(module.New("mfa", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, mfac.Key)
		module.Provide(r, mfac.EnrollmentKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			if err := module.Set(s, mfac.Key, NewLoginVerifier(app.DB, app.Encryption)); err != nil {
				return err
			}
			if err := module.Set(s, mfac.EnrollmentKey, NewEnrollmentPolicy(app.DB, app.Encryption, app.RBACService)); err != nil {
				return err
			}
			Mount(app)
			return nil
		})
		return nil
	}))
}
