// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	corenotify "github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// digestLeaderName is the coordinator lease that picks which node sends the scheduled digests.
const digestLeaderName = "scan-digest-runner"

// init registers the module; its adapters are plugins, so it mounts with the loaded runtime. The
// digest runner starts at boot, runs for the life of the process and is joined at shutdown.
func init() {
	module.Register(module.New("scans", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pluginsc.Key)
		module.Require(r, coordc.Key)
		var (
			runner *DigestRunner
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			runtime := module.Need(s, pluginsc.Key, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			MountWithRuntime(app, runtime) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			var recorder digestAudit
			if app.AuditLog != nil {
				recorder = app.AuditLog
			}
			dispatcher := corenotify.NewDispatcher(app.DB, app.Encryption, coresecrets.NewChannelLinkResolver(app.DB, app.Encryption)).SetPluginRuntime(app.PluginAdapters)
			runner = NewDigestRunner(NewDigestStore(app.DB), NewService(app.DB, nil, app.Logger), dispatcher, recorder,
				func(ctx context.Context) bool { return coord.LeaderOf(ctx, digestLeaderName) }, app.Logger)
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			var life context.Context
			life, cancel = context.WithCancel(context.WithoutCancel(boot))
			runner.Start(life)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			if runner != nil {
				runner.Wait()
			}
			return nil
		})
		return nil
	}))
}
