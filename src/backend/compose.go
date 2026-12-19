// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"

	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/module"
	corenotify "github.com/therealmcsparrow/mcharbor/core/notify"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/bootstrap"
	aiassistant "github.com/therealmcsparrow/mcharbor/modules/ai_assistant"
	"github.com/therealmcsparrow/mcharbor/modules/builds"
	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	containerbackups "github.com/therealmcsparrow/mcharbor/modules/container_backups"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	customnodes "github.com/therealmcsparrow/mcharbor/modules/custom_nodes"
	"github.com/therealmcsparrow/mcharbor/modules/environments"
	"github.com/therealmcsparrow/mcharbor/modules/images"
	"github.com/therealmcsparrow/mcharbor/modules/itsm"
	"github.com/therealmcsparrow/mcharbor/modules/maintenance"
	"github.com/therealmcsparrow/mcharbor/modules/networks"
	"github.com/therealmcsparrow/mcharbor/modules/registry"
	"github.com/therealmcsparrow/mcharbor/modules/scans"
	"github.com/therealmcsparrow/mcharbor/modules/schedules"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
	storagelocations "github.com/therealmcsparrow/mcharbor/modules/storage_locations"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
	"github.com/therealmcsparrow/mcharbor/modules/users"
	"github.com/therealmcsparrow/mcharbor/modules/volumes"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// The wiring modules below build the collaborators one module needs from several others.
// Each lives here, in the composition root, because naming more than one module is exactly
// what a module may not do; each declares what it reads, so the resolver orders it.

// wiring registers a composition module that runs build at mount time.
func wiring(name string, declare func(module.Registrar), build func(*module.Scope, *platform) error) {
	module.Register(module.New("wiring."+name, func(r module.Registrar) error {
		module.Require(r, platformKey)
		declare(r)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			p, err := module.Get(s, platformKey)
			if err != nil {
				return err
			}
			return build(s, p)
		})
		return nil
	}))
}

func init() {
	// Every stacks Service takes part in one hub, so its events, hooks and busy flags are shared.
	wiring("stack_deploy_hub", func(r module.Registrar) {
		module.Provide(r, stacks.HubKey)
	}, func(s *module.Scope, p *platform) error {
		return module.Set(s, stacks.HubKey, p.deployHub)
	})

	// The assistant's tools reach the other modules' services; the workflow service
	// inside reads the loaded plugin runtime.
	wiring("ai_tools", func(r module.Registrar) {
		module.Require(r, pluginsc.Key)
		module.Provide(r, aiassistant.ToolsKey)
	}, func(s *module.Scope, p *platform) error {
		// A workflow or stack the assistant saves checks its vault references against the user's
		// secrets.use, as the editor does.
		aiWorkflows := workflows.NewService(p.database, p.dockerPool, p.logger, p.enc,
			corenotify.NewDispatcher(p.database, p.enc, coresecrets.NewChannelLinkResolver(p.database, p.enc), p.app.PluginAdapters), p.cfg.DataDir, p.backupCrypto)
		aiWorkflows.SetSecretAuthorizer(p.rbacSvc.DenyAware())
		return module.Set(s, aiassistant.ToolsKey, bootstrap.NewAIToolBundle(p.database, p.auditLog, bootstrap.AIToolServices{
			Containers:   containers.NewService(p.dockerPool, p.database, p.cfg.DataDir, p.enc),
			Images:       images.NewService(p.dockerPool),
			Volumes:      volumes.NewService(p.dockerPool),
			Networks:     networks.NewService(p.dockerPool, p.agentPool),
			Stacks:       stacks.NewService(p.database, p.dockerPool, p.cfg.DataDir, p.enc, stacks.WithDeployHub(p.deployHub), stacks.WithPermissionChecker(p.rbacSvc.DenyAware())),
			Environments: environments.NewService(p.database, p.dockerPool, p.agentPool, p.enc),
			Users:        users.NewService(p.database, p.rbacSvc, p.authSvc),
			Workflows:    aiWorkflows,
			Alerts:       p.alertsService,
			Updates:      updates.NewService(p.database),
			Schedules:    schedules.NewService(p.database),
		}))
	})

	// Workflow nodes run through other modules: scanners, SBOMs, backups, stacks, storage,
	// custom nodes, plugin nodes (`plugin:<slug>:<key>` actions) and ITSM tickets.
	wiring("workflow_runtimes", func(r module.Registrar) {
		module.Require(r, pluginsc.Key)
		module.Require(r, itsm.ServiceKey)
		module.Require(r, customnodes.ExecutorKey)
		module.Provide(r, workflows.RuntimesKey)
	}, func(s *module.Scope, p *platform) error {
		var err error
		itsmSvc := module.Need(s, itsm.ServiceKey, &err)
		executor := module.Need(s, customnodes.ExecutorKey, &err)
		if err != nil {
			return err
		}
		app := p.app
		adapters := func() any { return app.PluginAdapters }
		return module.Set(s, workflows.RuntimesKey, workflows.Runtimes{
			ImageScanner:     scans.NewWorkflowScanner(p.database, p.enc, p.logger, adapters),
			SBOM:             scans.NewWorkflowSBOM(p.database, p.enc, p.dockerPool, p.logger, adapters),
			ContainerBackup:  containerbackups.NewWorkflowRunner(p.database, p.dockerPool, p.cfg.DataDir, app.BackupCrypto, app.Encryption, p.logger, adapters),
			StackLinker:      stacks.NewContainerLinker(p.database, p.dockerPool, p.cfg.DataDir, p.enc),
			StackDeployer:    stacks.NewWorkflowDeployer(stacks.NewService(p.database, p.dockerPool, p.cfg.DataDir, p.enc, stacks.WithDeployHub(p.deployHub))),
			StorageLocations: storagelocations.NewLocationReader(p.database, app.Encryption),
			StorageObjects:   storagelocations.NewObjectOperator(p.database, app.Encryption, adapters),
			Custom:           customnodes.NewBridge(executor),
			PluginNodes:      workflows.NewPluginNodeRuntime(adapters),
			ITSM:             itsmSvc,
		})
	})

	// Image builds from Git resolve secrets through the vault and push with the stored
	// registry logins; neither module is imported by builds itself.
	wiring("build_deps", func(r module.Registrar) {
		module.Require(r, pluginsc.Key)
		module.Provide(r, builds.DepsKey)
	}, func(s *module.Scope, p *platform) error {
		sbom := scans.NewBuildSBOMGenerator(p.database, p.enc, p.dockerPool, p.app.PluginAdapters, p.logger)
		return module.Set(s, builds.DepsKey, builds.Deps{
			Secrets:    builds.NewVaultSecretResolver(p.database, p.enc, p.rbacSvc),
			Registries: registry.NewService(p.database, p.enc),
			Post: builds.PostBuild{SBOM: sbom, SPDX: sbom,
				Redeployer: stacks.NewBuildRedeployer(p.database, stacks.NewService(p.database, p.dockerPool, p.cfg.DataDir, p.enc, stacks.WithDeployHub(p.deployHub)), p.rbacSvc)},
		})
	})

	// Configuration as code: export, plan and apply over the owning modules' services.
	wiring("configsync", func(r module.Registrar) {
		module.Require(r, stacks.ServiceKey)
		module.Provide(r, configsync.SetupKey)
	}, func(s *module.Scope, p *platform) error {
		stackSvc, err := module.Get(s, stacks.ServiceKey)
		if err != nil {
			return err
		}
		return module.Set(s, configsync.SetupKey, bootstrap.ConfigSyncSetup(p.app, p.alertsService, stackSvc))
	})

	// Maintenance mode opens a change ticket through the same ITSM service.
	wiring("maintenance_tickets", func(r module.Registrar) {
		module.Require(r, itsm.ServiceKey)
		module.Provide(r, maintenance.EmitterKey)
	}, func(s *module.Scope, _ *platform) error {
		svc, err := module.Get(s, itsm.ServiceKey)
		if err != nil {
			return err
		}
		return module.Set[maintenance.TicketEmitter](s, maintenance.EmitterKey, svc)
	})

	// Container update policies run once scans can resolve a scanner engine for their
	// vulnerability gate.
	wiring("update_runner", func(r module.Registrar) {
		module.Require(r, pluginsc.Key)
		module.Provide(r, updates.RunnerKey)
	}, func(s *module.Scope, p *platform) error {
		return module.Set(s, updates.RunnerKey, updates.RunnerDeps{
			Targets: bootstrap.NewContainerUpdateTargets(p.dockerPool, p.agentPool, p.database, p.cfg.DataDir, p.enc),
			Scanner: scans.NewUpdateScanGate(p.database, p.enc, p.app.PluginAdapters, p.logger),
		})
	})

	// The hourly capacity sweep samples storage destinations too, and a plugin-owned
	// destination reports its quota only through the plugin runtime, which exists long
	// after the collector started. The service is fully built before the collector is
	// given it, so the sweep never sees a half-wired reader; until then it records root
	// filesystems only, a partial answer rather than a wrong one.
	wiring("capacity_storage", func(r module.Registrar) {
		module.Require(r, pluginsc.Key)
	}, func(_ *module.Scope, p *platform) error {
		capacityStorage := storagelocations.NewService(p.database, p.app.Encryption)
		capacityStorage.SetPluginRuntime(p.app.PluginAdapters)
		p.metricsCollector.SetStorageUsage(capacityStorage)
		return nil
	})
}
