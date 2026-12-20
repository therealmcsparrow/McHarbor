// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import (
	"context"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; its directory poller runs on the elected node only.
func init() {
	module.Register(module.New("scim", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Optional(r, fingerprints.Key)
		var app *router.AppDeps
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			// The encryption status page counts SCIM bearers still fingerprinted with the pre-ring key.
			if reg, ok := module.Lookup(s, fingerprints.Key); ok && app.DB != nil && app.Encryption != nil {
				fp := NewService(app.DB, app.Encryption)
				reg.Add(fp.CountLegacyFingerprints)
				reg.AddMover(fp.RefingerprintLegacy)
			}
			Mount(app, coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			refingerprintAtStart(boot, app)
			return nil
		})
		return nil
	}))
}

// refingerprintAtStartTimeout bounds the boot-time pass so a slow database delays start-up by
// seconds, not a minute; what it does not finish, the next boot or the encryption sweep moves.
const refingerprintAtStartTimeout = 15 * time.Second

// refingerprintAtStart moves SCIM bearer fingerprints to the ring key once per boot (the ring is
// loaded before modules start), so disabled or idle endpoints do not hold the status count up.
// A failure is logged and boot continues: the on-request fallback still authenticates them.
func refingerprintAtStart(boot context.Context, app *router.AppDeps) {
	if app == nil || app.DB == nil || app.Encryption == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(boot), refingerprintAtStartTimeout)
	defer cancel()
	moved, err := NewService(app.DB, app.Encryption).RefingerprintLegacy(ctx)
	if err != nil {
		app.Logger.Warn("re-fingerprinting scim bearers at start failed", "moved", moved, "error", err)
		return
	}
	if moved > 0 {
		app.Logger.Info("scim bearer fingerprints moved to the key ring", "moved", moved)
	}
}
