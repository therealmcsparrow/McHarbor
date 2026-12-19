// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Deps is what an image build reaches across modules: vault secrets, stored registry
// logins and the post-build SBOM and redeploy steps.
type Deps struct {
	Secrets    SecretResolver
	Registries RegistryCredentials
	Post       PostBuild
}

// DepsKey names the build collaborators; the composition root builds them once the plugin
// runtime (where SBOM generators live) has loaded.
var DepsKey = module.NewKey[Deps]("builds.deps")

func init() {
	module.Register(module.New("builds", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, DepsKey)
		module.Require(r, coordc.Key)
		var mounted *Service
		var app *router.AppDeps
		// References stored before saves were checked are recorded once, so builds keep resolving;
		// a seed another node holds or one that fails is retried for the application's lifetime.
		r.OnStart(func(context.Context) error {
			if mounted != nil {
				mounted.StartSecretReferenceSeed(app.ContextOrBackground(), app.AuditLog) //nolint:contextcheck // the retries outlive boot; the app context ends them
			}
			return nil
		})
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app = module.Need(s, router.AppKey, &err)
			deps := module.Need(s, DepsKey, &err)
			coord := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			svc := Mount(app, deps.Secrets, deps.Registries, deps.Post, coord) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			mounted = svc
			registerLeakSource(app.DB)
			return registerContextHop(app.NodeLink, svc)
		})
		return nil
	}))
}
