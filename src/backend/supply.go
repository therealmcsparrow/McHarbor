// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	hac "github.com/therealmcsparrow/mcharbor/core/contracts/ha"
	"github.com/therealmcsparrow/mcharbor/core/contracts/hostinfo"
	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/contracts/selfrestart"
	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/nativeupdate"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/selfhost"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
	"github.com/therealmcsparrow/mcharbor/modules/activity"
	modAgent "github.com/therealmcsparrow/mcharbor/modules/agent"
	"github.com/therealmcsparrow/mcharbor/modules/agentreleases"
	"github.com/therealmcsparrow/mcharbor/modules/alerts"
	apikeys "github.com/therealmcsparrow/mcharbor/modules/api_keys"
	"github.com/therealmcsparrow/mcharbor/modules/appstore"
	modAudit "github.com/therealmcsparrow/mcharbor/modules/audit"
	"github.com/therealmcsparrow/mcharbor/modules/autoheal"
	"github.com/therealmcsparrow/mcharbor/modules/cluster"
	"github.com/therealmcsparrow/mcharbor/modules/compliancepacks"
	"github.com/therealmcsparrow/mcharbor/modules/compute_console"
	containerbackups "github.com/therealmcsparrow/mcharbor/modules/container_backups"
	"github.com/therealmcsparrow/mcharbor/modules/container_backups/snapshotdrivers"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	"github.com/therealmcsparrow/mcharbor/modules/encryptionkeys"
	"github.com/therealmcsparrow/mcharbor/modules/git"
	"github.com/therealmcsparrow/mcharbor/modules/hostservices"
	"github.com/therealmcsparrow/mcharbor/modules/images"
	modInstanceBackup "github.com/therealmcsparrow/mcharbor/modules/instancebackup"
	"github.com/therealmcsparrow/mcharbor/modules/itsm"
	"github.com/therealmcsparrow/mcharbor/modules/maintenance"
	"github.com/therealmcsparrow/mcharbor/modules/metrics"
	"github.com/therealmcsparrow/mcharbor/modules/plugin_runtime"
	"github.com/therealmcsparrow/mcharbor/modules/push"
	"github.com/therealmcsparrow/mcharbor/modules/reconciler"
	"github.com/therealmcsparrow/mcharbor/modules/scans"
	"github.com/therealmcsparrow/mcharbor/modules/settings"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
	storagelocations "github.com/therealmcsparrow/mcharbor/modules/storage_locations"
	"github.com/therealmcsparrow/mcharbor/modules/support"
	"github.com/therealmcsparrow/mcharbor/modules/system"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
	"github.com/therealmcsparrow/mcharbor/modules/users"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// platformKey names the platform for the wiring modules in this package; no module
// package can name it.
var platformKey = module.NewKey[*platform]("platform")

// supply hands the host every value the platform owns and every adapter a module
// declares for a collaborator another module implements (module-boundaries rule 2).
func (p *platform) supply(h *module.Host) error {
	app, database, enc := p.app, p.database, p.enc
	jobs := make([]error, 0, len(p.jobs))
	for _, j := range p.jobs {
		jobs = append(jobs, module.Supply(h, j.key, j.job))
	}
	return errors.Join(errors.Join(jobs...),
		module.Supply(h, platformKey, p),
		module.Supply(h, router.AppKey, app),
		module.Supply(h, coordinator.Key, p.coord),
		module.Supply[coordc.Leader](h, coordc.Key, p.coord),
		module.Supply[clusterc.Provider](h, clusterc.Key, p.clusterSvc),
		module.Supply[hac.Mode](h, hac.Key, p.haController),
		module.Supply(h, cluster.ServiceKey, p.clusterSvc),
		module.Supply(h, cluster.HAKey, p.haController),
		module.Supply(h, hostinfo.Key, hostinfo.Facts{Native: system.RunningNatively(),
			SelfUpdate: nativeupdate.New(p.cfg.InstallKind, p.cfg.DataDir, p.logger).Supported() == nil}),
		module.Supply[pushc.Notifier](h, pushc.Key, p.pushSvc),
		module.Supply(h, push.ServiceKey, p.pushSvc),
		module.Supply(h, alertingc.IncidentKey, p.incidentRoute),
		module.Supply(h, support.LogRingKey, p.logRing),
		module.Supply(h, tlsreload.Key, p.tlsHolder),
		module.Supply(h, selfrestart.Key, selfrestart.Func(func(ctx context.Context) error {
			_, err := p.restartSvc.RestartSelf(ctx)
			return err
		})),
		module.Supply(h, settings.NativeHostKey, settingsNativeHost(p.cfg.DataDir, p.restartSvc)),
		module.Supply(h, system.HostKey, system.Host{SelfExit: selfExitFunc(&p.selfRestart, p.restartRequested),
			UpdateLeader: func(ctx context.Context) bool { return p.coord.LeaderOf(ctx, string(cluster.RoleHostUpdateScheduler)) },
			Modules:      p.describeModules(h)}),
		module.Supply[selfhost.Runner](h, hostservices.SelfKey, system.NewService(app.DockerPool, app.Logger)),
		module.Supply(h, compute_console.BridgeKey, p.agentBridge),
		// The agent's offline replay writes activity and metrics rows through their owners.
		module.Supply[modAgent.OfflineEventClassifier](h, modAgent.ClassifierKey, activity.OfflineClassifier{}),
		module.Supply[modAgent.OfflineMetricsIngester](h, modAgent.IngesterKey, metrics.NewOfflineIngester(database)),
		module.Supply(h, agentreleases.ReleaseSinkKey, modAgent.SetReleaseSource),
		module.Supply[compliancepacks.SBOMCoverage](h, compliancepacks.SBOMKey, scans.NewSBOMCoverage(database)),
		module.Supply(h, reconciler.ResponderKey, p.reconcileResponder),
		module.Supply[reconciler.RemoteAccessor](h, reconciler.RemotesKey, git.NewService(database, enc)),
		module.Supply[modInstanceBackup.Uploader](h, modInstanceBackup.UploaderKey,
			instanceBackupStorage{bridge: storagelocations.NewHostBridge(app, storagelocations.NewService(database, enc))}),
		module.Supply[updates.AgentBinaries](h, updates.BinariesKey, modAgent.Binaries{}),
		module.Supply[users.APIKeyArchiver](h, users.ArchiverKey, apikeys.NewService(database, p.rbacSvc)),
		module.Supply(h, appstore.ServiceKey, appstore.NewServiceWithStacks(database, stacks.NewAppInstaller(stacks.NewService(database, p.dockerPool, p.cfg.DataDir, enc, stacks.WithDeployHub(p.deployHub), stacks.WithPermissionChecker(p.rbacSvc.DenyAware()))),
			scans.NewInstallScanner(database, enc, p.logger, func() any { return app.PluginAdapters }), p.logger, appstore.NewCatalogResolver(database))),
		module.Supply(h, plugin_runtime.ReloadKey, p.rescanPlugins),
		module.Supply[plugin_runtime.BuiltinSnapshotSpecs](h, plugin_runtime.SnapshotsKey, snapshotdrivers.Specs),
		module.Supply(h, itsm.AckHookKey, alerts.NoteAcknowledged),
		// Maintenance pauses alerts, auto-heal and container update policies per environment.
		module.Supply(h, maintenance.GatesKey, []func(maintc.Gate){alerts.SetMaintenanceGate, autoheal.SetMaintenanceGate, updates.SetMaintenanceGate, images.SetMaintenanceGate}),
		module.Supply(h, containerbackups.ServiceKey, p.containerBackupSvc),
		module.Supply[containerbackups.ContainerRecreator](h, containerbackups.RecreatorKey, containers.NewRecreator(p.dockerPool, database, p.cfg.DataDir, enc)),
		module.Supply(h, modAudit.LoggingKey, p.auditLoggingSvc),
		module.Supply[storagelocations.BackupMigrator](h, storagelocations.MigratorKey,
			containerbackups.NewRunMigrator(database, p.dockerPool, p.cfg.DataDir, app.BackupCrypto, app.Encryption, p.logger)),
		module.Supply(h, workflows.BridgeKey, p.workflowBridge),
		module.Supply(h, encryptionkeys.RingKey, p.keyReloader),
		module.Supply[unseal.Gate](h, unseal.Key, p.sealGate),
		module.Supply(h, unseal.ControllerKey, p.sealGate),
		// The modules that own token fingerprints add their legacy counters here when they mount.
		module.Supply(h, fingerprints.Key, fingerprints.NewRegistry()),
	)
}
