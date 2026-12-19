// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package envmigrate moves everything an environment runs to another host inside this McHarbor:
// stacks with their data, standalone containers and the secrets they use. It plans a dry run, runs
// stack by stack with verification and rollback, and leaves the source untouched until the operator
// commits; retiring the old environment is the existing environment merge.
package envmigrate

import (
	"context"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// runnerJob is the coordinator lease of the migration runner: one node drives every run.
const runnerJob = "envmigrate_runner"

// init registers the module. It moves stacks through the stacks contract and copies data and
// standalone containers through the containers contracts; without the containers module a plan says
// copying is unavailable. It imports none of those modules.
func init() {
	module.Register(module.New("envmigrate", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		module.Require(r, stacksc.RehomerKey)
		module.Optional(r, containersc.DataCopierKey)
		module.Optional(r, containersc.ContainerMoverKey)
		module.Optional(r, dr.Key)
		module.Optional(r, dr.MoveActivityKey)
		module.Optional(r, maintc.SwitchKey)
		module.Optional(r, ibc.Key)
		var (
			svc    *Service
			coord  *coordinator.Coordinator
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			rehomer := module.Need(s, stacksc.RehomerKey, &err)
			if err != nil {
				return err
			}
			copier, _ := module.Lookup(s, containersc.DataCopierKey)
			mover, _ := module.Lookup(s, containersc.ContainerMoverKey)
			root, _ := module.Lookup(s, dr.Key)
			moves, _ := module.Lookup(s, dr.MoveActivityKey)
			maint, _ := module.Lookup(s, maintc.SwitchKey)
			backup, _ := module.Lookup(s, ibc.Key)
			svc = NewService(Deps{
				DB: app.DB, Stacks: rehomer, Copier: copier, Mover: mover, Hosts: dockerHosts{pool: app.DockerPool},
				Vault: secrets.NewService(app.DB, app.Encryption, app.RBACService.DenyAware()), DataRoot: root, Moves: moves, Maint: maint,
				Backup: backup, Authz: app.RBACService.DenyAware(), Audit: app.AuditLog, Log: app.Logger,
				Holds:  func() bool { return coord.Holds(runnerJob) },
				NodeID: app.Config.NodeID,
			})
			Mount(app, NewHandler(app, svc))
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if demo.Active() {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// A commit step this node was running when it last stopped has no owner any more.
			svc.ReleaseOrphanLocks(ctx)
			// goroutine lifecycle: Run returns when OnStop cancels ctx; each tick's workers run on ctx too.
			go coord.Run(ctx, runnerJob, 5*time.Second, func(tick context.Context) { svc.Tick(tick, ctx) })
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			if svc != nil {
				svc.Wait()
			}
			return nil
		})
		return nil
	}))
}
