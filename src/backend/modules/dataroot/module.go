// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package dataroot owns an environment's data root: the setting, its validation on the host,
// the folder allocator behind core/contracts/dataroot and, from v2, the move.
package dataroot

import (
	"context"

	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// serviceKey hands the service from the module that builds it to the move half; it is private
// to this package, so no other module can depend on it.
var serviceKey = module.NewKey[*Service]("dataroot.service")

// init registers the module in two halves. Stacks and containers take the resolver and provide
// the move participants, so one module that did both would be a dependency cycle: "dataroot"
// mounts before them and "dataroot.move" after them.
func init() {
	module.Register(coreModule())
	module.Register(moveModule())
	module.Register(replayModule())
}

// coreModule provides the data-root contract, mounts /data-root and follows agent connections so
// a stored root reaches an agent that was offline when it was set.
func coreModule() module.Module {
	return module.New("dataroot", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, dr.Key)
		module.Provide(r, serviceKey)
		module.Provide(r, ReplayerKey)
		module.Provide(r, dr.MoveActivityKey)
		var connector *Connector
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			svc := NewService(app.DB, app.AgentPool, NewLocalRunner(app.DockerPool, app.Config.DataDir), r.Hooks(), coredemo.Active, app.Logger)
			svc.binders = dockerBinders(app.DockerPool)
			if app.PluginRoutes != nil {
				svc.plugins = newPluginParticipants(app.PluginRoutes, plugincaps.Default.DataRootParticipants)
			}
			if app.AuditLog != nil {
				svc.audit = app.AuditLog
			}
			if app.RBACService != nil {
				svc.hostSelfFor = func(ctx context.Context, userID string) (bool, error) {
					return app.RBACService.HasPermissionUnlessDenied(ctx, userID, "", rbac.PermHostSelfManage)
				}
			}
			if app.RBACService != nil && app.AuthService != nil {
				svc.requesterOK = func(ctx context.Context, userID string) (bool, error) {
					u, err := app.AuthService.ValidateUserByIDContext(ctx, userID)
					if err != nil || u == nil {
						return false, err
					}
					return app.RBACService.HasPermissionUnlessDenied(ctx, userID, "", PermDataRootMove)
				}
			}
			Mount(app, NewHandler(app, svc))
			connector = NewConnector(svc)
			if err := connector.Subscribe(r.Hooks()); err != nil {
				app.Logger.Error("dataroot: not following agent connections", "error", err)
			}
			if err := module.Set(s, serviceKey, svc); err != nil {
				return err
			}
			if err := module.Set(s, ReplayerKey, NewReplayer(svc)); err != nil {
				return err
			}
			if err := module.Set[dr.MoveActivity](s, dr.MoveActivityKey, NewMoveStore(app.DB)); err != nil {
				return err
			}
			return module.Set(s, dr.Key, svc.Resolver())
		})
		r.OnStop(func(context.Context) error {
			if connector != nil {
				connector.Stop()
			}
			return nil
		})
		return nil
	})
}

// moveModule gives the service the participants, the backup lookup and runner, the cluster leader
// and the step-up parker once their modules have mounted, and builds the recovery job; each is optional, and an
// absent participant plans as nothing to move.
func moveModule() module.Module {
	return module.New("dataroot.move", func(r module.Registrar) error {
		module.Require(r, serviceKey)
		module.Optional(r, dr.StacksParticipantKey)
		module.Optional(r, dr.ContainersParticipantKey)
		module.Optional(r, backup.PlanLookupKey)
		module.Optional(r, backup.Key)
		module.Optional(r, coordc.Key)
		module.Optional(r, approvalsc.StepUpKey)
		module.Provide(r, RecoveryJobKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			svc, err := module.Get(s, serviceKey)
			if err != nil {
				return err
			}
			stacks, _ := module.Lookup(s, dr.StacksParticipantKey)
			containers, _ := module.Lookup(s, dr.ContainersParticipantKey)
			plans, _ := module.Lookup(s, backup.PlanLookupKey)
			svc.useMoveDeps([]dr.Participant{stacks, containers}, plans)
			if runner, ok := module.Lookup(s, backup.Key); ok {
				svc.backups = runner
			}
			if parker, ok := module.Lookup(s, approvalsc.StepUpKey); ok {
				svc.parker = parker
			}
			if leader, ok := module.Lookup(s, coordc.Key); ok && leader != nil {
				svc.leads = func(ctx context.Context) bool { return leader.LeaderOf(ctx, LeaderLease) }
			}
			if err := svc.FollowConnections(r.Hooks()); err != nil {
				svc.logger.Error("dataroot: moves not resumed on agent connect", "error", err)
			}
			return module.Set(s, RecoveryJobKey, module.Job(newRecoveryJob(svc)))
		})
		return nil
	})
}
