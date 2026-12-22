// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	sealedc "github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// ServiceKey names the service Mount built, for the composition root's adapters that
// must share its secret resolver and pinned values (configuration as code, GitOps backup).
var ServiceKey = module.NewKey[*Service]("stacks.service")

// HubKey names the DeployHub the composition root shares between every stacks Service.
var HubKey = module.NewKey[*DeployHub]("stacks.deploy_hub")

// init registers the module and its boot-time maintenance of stacks at rest.
func init() {
	module.Register(module.New("stacks", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, dr.Key)
		module.Optional(r, sealedc.Key)
		module.Optional(r, wfc.Key)
		module.Optional(r, HubKey)
		module.Optional(r, unseal.Key)
		module.Provide(r, ServiceKey)
		module.Provide(r, stacksc.Key)
		module.Provide(r, stacksc.ComposeKey)
		module.Provide(r, stacksc.EnvImporterKey)
		module.Provide(r, stacksc.ScalerKey)
		module.Provide(r, stacksc.SleeperKey)
		module.Provide(r, dr.StacksParticipantKey)
		module.Provide(r, stacksc.RehomerKey)
		var mounted *Service
		var app *router.AppDeps
		// References stored before saves were checked are recorded once, so they keep resolving.
		// A seed another node holds or one that fails is retried in the background, for the
		// application's lifetime.
		r.OnStart(func(context.Context) error {
			if mounted != nil {
				mounted.SweepComposeRuns()
				mounted.StartSecretReferenceSeed(app.ContextOrBackground(), app.AuditLog) //nolint:contextcheck // the retries outlive boot; the app context ends them
			}
			return nil
		})
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			var err error
			app, err = module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			// The composition root builds the one hub every stacks Service shares; a host that
			// supplies none (a module test) gets a hub of its own.
			hub, ok := module.Lookup(s, HubKey)
			if !ok {
				hub = NewDeployHub()
			}
			if p, ok := module.Lookup(s, sealedc.Key); ok {
				setSealedSecrets(p)
			}
			svc := Mount(app, WithDeployHub(hub))
			registerLeakSources(svc)
			if res, ok := module.Lookup(s, dr.Key); ok {
				svc.SetDataRoot(res)
			}
			runner, _ := module.Lookup(s, wfc.Key)
			hub.Attach(r.Hooks(), runner, app.AuditLog)
			if err := module.Set(s, ServiceKey, svc); err != nil {
				return err
			}
			if err := module.Set[stacksc.OwnedDeployer](s, stacksc.Key, svc); err != nil {
				return err
			}
			if err := module.Set(s, stacksc.ComposeKey, NewComposeDeployer(svc)); err != nil {
				return err
			}
			if err := module.Set(s, stacksc.EnvImporterKey, NewEnvImporter(svc)); err != nil {
				return err
			}
			if err := module.Set[stacksc.Scaler](s, stacksc.ScalerKey, svc); err != nil {
				return err
			}
			if err := module.Set[stacksc.Sleeper](s, stacksc.SleeperKey, svc); err != nil {
				return err
			}
			if err := module.Set(s, dr.StacksParticipantKey, NewDataRootParticipant(svc)); err != nil {
				return err
			}
			if err := module.Set(s, stacksc.RehomerKey, NewRehomer(svc)); err != nil {
				return err
			}
			// The sweep encrypts env vars; on a sealed node it runs after the unseal instead.
			gate, _ := module.Lookup(s, unseal.Key)
			unseal.RunNowOrOnUnseal(ctx, gate, "stacks.atrest", func(ctx context.Context) { maintainAtRest(ctx, app) })
			mounted = svc
			return nil
		})
		return nil
	}))
}

// maintainAtRest runs the idempotent sweeps over stored stacks. Migration 112 added the
// marker column, but the re-encryption needs the Go encryption service, so it runs here; a
// failure is logged and tolerated, because one undecryptable row must not stop the boot.
// A stack that is never redeployed is never rewritten, so its env file is tightened to
// 0600 here, and a ${secret:NAME} no resolver covers is reported rather than passed on.
func maintainAtRest(ctx context.Context, app *router.AppDeps) {
	svc := NewService(app.DB, app.DockerPool, app.Config.DataDir, app.Encryption)
	if err := svc.BackfillEnvVarEncryption(ctx); err != nil {
		app.Logger.Error("encrypting stack environment variables at rest failed", "error", err)
	}
	svc.TightenEnvFilePermissions()
	svc.WarnUnresolvedReferences(ctx)
}
