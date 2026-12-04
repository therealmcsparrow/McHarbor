// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the convert-to-Compose routes. stacks is the consumer-side view of the stacks
// module, supplied by main.go so neither module imports the other.
func Mount(app *router.AppDeps, stacks StackDeployer) {
	var extra []string
	if app.BackupCrypto != nil {
		extra = append(extra, app.BackupCrypto.KeyMaterialBase64())
	}
	svc := NewService(NewDockerEngine(app.DockerPool), stacks, envredact.PinnedFromConfig(app.Config, extra...))
	h := NewHandler(app, svc)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/compose-convert", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermContainersView)).Post("/preview", h.HandlePreview, apispec.Scoped(), apispec.Request(PreviewRequest{}), apispec.Response(Preview{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermStacksManage), rbac.RequirePermission(app.RBACService, rbac.PermContainersManage)).
				Post("/adopt", h.HandleAdopt, apispec.Scoped(), apispec.Request(AdoptRequest{}), apispec.Response(AdoptResult{}))
		})
	})
}
