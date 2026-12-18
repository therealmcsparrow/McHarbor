// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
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
// write-back and configuration backup.
func init() {
	module.Register(module.New("gitops", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Require(r, envc.Key)
		module.Require(r, stacksc.Key)
		module.Require(r, WritebackKey)
		module.Require(r, ConfigBackupKey)
		module.Require(r, PushRedeployKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			envs := module.Need(s, envc.Key, &err)
			stacks := module.Need(s, stacksc.Key, &err)
			writeback := module.Need(s, WritebackKey, &err)
			backup := module.Need(s, ConfigBackupKey, &err)
			push := module.Need(s, PushRedeployKey, &err)
			if err != nil {
				return err
			}
			svc := Mount(app, coord, envs, stacks) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			AttachWriteback(app, svc, writeback)
			AttachConfigBackup(app, svc, backup)
			svc.AttachPushRedeployer(push)
			return nil
		})
		return nil
	}))
}
