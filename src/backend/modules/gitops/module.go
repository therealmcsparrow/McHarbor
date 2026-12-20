// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"log/slog"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// WritebackKey and ConfigBackupKey name the cross-module collaborators of write-back and
// configuration backup; the composition root builds them over the stacks and git modules.
var (
	WritebackKey    = module.NewKey[WritebackDeps]("gitops.writeback")
	ConfigBackupKey = module.NewKey[ConfigBackupDeps]("gitops.config_backup")
	// PushRedeployKey names the stacks-side collaborator of push redeploys.
	PushRedeployKey = module.NewKey[PushRedeployer]("gitops.push_redeploy")
)

// init registers the module: sync, previews over the ephemeral-environment contract,
// write-back, configuration backup, and the stack source creator the importer puts imported
// Git stacks under Git through.
func init() {
	module.Register(module.New("gitops", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Require(r, envc.Key)
		module.Require(r, stacksc.Key)
		module.Require(r, WritebackKey)
		module.Require(r, ConfigBackupKey)
		module.Require(r, PushRedeployKey)
		module.Require(r, RepoKey)
		module.Provide(r, gitc.Key)
		var mounted *Service
		// Git sources that predate the allow-list get it seeded once from what they already use.
		r.OnStart(func(ctx context.Context) error {
			if mounted == nil {
				return nil
			}
			n, err := mounted.SeedAllowedSecrets(ctx)
			if err != nil {
				slog.Warn("gitops: seeding the allowed vault secrets failed; retried on the next start", "error", err)
			} else if n > 0 {
				slog.Info("gitops: seeded the allowed vault secrets of existing Git sources", "stacks", n)
			}
			return nil
		})
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			envs := module.Need(s, envc.Key, &err)
			stacks := module.Need(s, stacksc.Key, &err)
			writeback := module.Need(s, WritebackKey, &err)
			backup := module.Need(s, ConfigBackupKey, &err)
			push := module.Need(s, PushRedeployKey, &err)
			repos := module.Need(s, RepoKey, &err)
			if err != nil {
				return err
			}
			svc := Mount(app, coord, envs, stacks) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			AttachWriteback(app, svc, writeback)
			AttachConfigBackup(app, svc, backup)
			svc.AttachPushRedeployer(push)
			mounted = svc
			return module.Set(s, gitc.Key, NewStackSourceCreator(svc, repos))
		})
		return nil
	}))
}
