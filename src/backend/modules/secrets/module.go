// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"time"

	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	sealedc "github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
	"github.com/therealmcsparrow/mcharbor/internal/atrest"
)

// init registers the vault module. At mount it seals plaintext credential columns in place
// and then adopts every module-owned credential into the vault; both are idempotent and
// non-fatal, because a credential that cannot move keeps working from its own column. They run
// at start, after every module mounted, so the stacks module (which reads the sealed-storage port
// this module provides) can mount after it and still have its own at-rest sweep done first.
// With a coordinator, the elected node also posts the rotation and expiry reminder.
func init() {
	module.Register(module.New("secrets", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, sealedc.Key)
		module.Optional(r, coordc.Key)
		module.Optional(r, approvalsc.ProposerKey)
		module.Optional(r, unseal.Key)
		var (
			app    *router.AppDeps
			coord  coordc.Leader
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app, err = module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			if c, cerr := module.Get(s, coordc.Key); cerr == nil {
				coord = c
			}
			// Without the approvals module a two-person policy cannot be set, and an existing one fails closed.
			var proposer approvalsc.Proposer
			if p, perr := module.Get(s, approvalsc.ProposerKey); perr == nil {
				proposer = p
			}
			if err := module.Set[sealedc.Port](s, sealedc.Key, newSealedPort(app)); err != nil {
				return err
			}
			Mount(app, proposer)
			// Both sweeps encrypt; on a sealed node they run after the unseal instead of failing now.
			gate, _ := module.Lookup(s, unseal.Key)
			unseal.RunNowOrOnUnseal(ctx, gate, "secrets.atrest", func(ctx context.Context) {
				atrestCtx, cancelAtrest := context.WithTimeout(ctx, 2*time.Minute)
				atrest.Run(atrestCtx, app.DB, app.Encryption, app.Logger)
				cancelAtrest()
				if err := coresecrets.NewService(app.DB, app.Encryption, app.RBACService).BootAdopt(ctx); err != nil {
					app.Logger.Error("adopting module credentials into the secrets vault failed", "error", err)
				}
			})
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if app != nil {
				adoptAtStart(boot, app)
			}
			if app == nil {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: ends when OnStop cancels ctx.
			go newDockerSealedMonitor(newSealedStore(app.DB, app.Encryption), app.DockerPool, r.Hooks(), app.Logger, coredemo.Active).Run(ctx)
			if coord != nil {
				// goroutine lifecycle: ends when OnStop cancels ctx.
				go runReminder(ctx, app, coord)
			}
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}

// runReminder checks the vault's due set on startup and every reminderInterval, on the leader only.
func runReminder(ctx context.Context, app *router.AppDeps, coord coordc.Leader) {
	reminder := NewReminder(app.DB)
	once := func() {
		if !coord.LeaderOf(ctx, reminderRole) {
			return
		}
		if _, err := reminder.RunOnce(ctx); err != nil {
			app.Logger.Error("secrets: rotation reminder failed", "error", err)
		}
	}
	once()
	ticker := time.NewTicker(reminderInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			once()
		}
	}
}

// adoptAtStart seals plaintext credential columns in place and adopts every module-owned credential
// into the vault, bounded to two minutes; a failure is logged and tolerated.
func adoptAtStart(ctx context.Context, app *router.AppDeps) {
	atrestCtx, cancelAtrest := context.WithTimeout(ctx, 2*time.Minute)
	atrest.Run(atrestCtx, app.DB, app.Encryption, app.Logger)
	cancelAtrest()
	if err := coresecrets.NewService(app.DB, app.Encryption, app.RBACService).BootAdopt(ctx); err != nil {
		app.Logger.Error("adopting module credentials into the secrets vault failed", "error", err)
	}
}
