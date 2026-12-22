// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// UploaderKey and RestoreHooksKey name where exports go and what a restore calls back
// into (restart, plugin reconcile, the audited intent); the composition root supplies the
// uploader and builds the hooks once the plugin store exists.
var (
	UploaderKey     = module.NewKey[Uploader]("instancebackup.uploader")
	RestoreHooksKey = module.NewKey[RestoreHooks]("instancebackup.restore_hooks")
)

// init registers instance backup. Exports interrupted by the last shutdown are failed at
// mount; the scheduler (never in demo mode) and any restore left half-done start at boot.
func init() {
	module.Register(module.New("instancebackup", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Require(r, UploaderKey)
		module.Require(r, RestoreHooksKey)
		module.Optional(r, clusterc.Key)
		module.Optional(r, unseal.Key)
		module.Provide(r, ibc.Key)
		var (
			svc      *Service
			uploader Uploader
			coord    coordc.Leader
			cancel   context.CancelFunc = func() {}
		)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordc.Key, &err)
			uploader = module.Need(s, UploaderKey, &err)
			hooks := module.Need(s, RestoreHooksKey, &err)
			if err != nil {
				return err
			}
			var life context.Context
			life, cancel = context.WithCancel(context.WithoutCancel(ctx))
			svc = NewService(life, app.DB, coredb.DriverOf(), app.Encryption, app.Config.DataDir, app.Config.Secret, app.Logger)
			if err := svc.FailInterrupted(ctx); err != nil {
				app.Logger.Warn("instance backup: marking interrupted exports", "error", err)
			}
			if err := module.Set(s, ibc.Key, NewPreUpgrade(svc, uploader)); err != nil {
				return err
			}
			Mount(app, svc, uploader)
			svc.SetRestoreHooks(hooks)
			if gate, ok := module.Lookup(s, unseal.Key); ok && gate != nil {
				svc.SetSealState(func() bool { return gate.State() != unseal.StateDisabled })
			}
			if cluster, ok := module.Lookup(s, clusterc.Key); ok {
				svc.SetLiveNodes(clusterLiveNodes(cluster))
			}
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if !coredemo.Active() {
				svc.StartScheduler(func(ctx context.Context) bool { return coord.LeaderOf(ctx, "instance-backup-scheduler") }, uploader)
			}
			svc.ResumeInBackground()
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}

// clusterLiveNodes reads the other live nodes from the cluster membership at restore time; a
// provider with no membership attached (a single-node build) reports none.
func clusterLiveNodes(p clusterc.Provider) LiveNodes {
	return func(ctx context.Context) ([]string, error) {
		if p == nil {
			return nil, nil
		}
		info := p.Info()
		if info == nil || info.Membership() == nil {
			return nil, nil
		}
		nodes, err := info.Membership().List(ctx)
		if err != nil {
			return nil, err
		}
		return liveOtherNodes(nodes), nil
	}
}

// liveOtherNodes names every node other than this one whose heartbeat is current.
func liveOtherNodes(nodes []clusterc.Instance) []string {
	var out []string
	for _, n := range nodes {
		if n.Alive && !n.Self {
			name := n.Hostname
			if name == "" {
				name = n.ID
			}
			out = append(out, name)
		}
	}
	return out
}
