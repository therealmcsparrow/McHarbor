// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Mount registers the secrets vault routes.
//
// Every route carries a permission gate. Two of them are worth reading twice:
//
//   - The `manage` routes gate on `secrets.manage`, but the scope arrives in
//     the request body, which middleware cannot see. The extra
//     `secrets.manage_global` requirement for a global-scoped secret is
//     enforced in the service (`requireGlobalAuthority`). Removing it there
//     removes it entirely.
//   - `/apply` gates on `secrets.apply`, not `secrets.manage`. Rotating a value
//     and restarting whatever runs it are different authorities, and one key
//     covering both would hand the second out silently with the first.
//   - `/reveal` gates on `secrets.reveal`, which ships in no role preset. It is
//     reachable only through an approved, time-bounded elevation, and — because
//     `core/rbac/rbac.go` does not fold elevations into the API-key path — only
//     from an interactive session. That is deliberate. Do not "fix" it. The gate also lets
//     `secrets.manage_global` through; the handler honours it only while the solo-reveal
//     setting is on, never for an API key, and records `path=solo` in the audit row.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)
	src := newSourcesHandler(app, h)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/secrets", func(r *apispec.Router) {
			// External sources are installation-wide: changing one needs secrets.manage_global, testing
			// one fetches through its login (secrets.use), and a refresh rewrites a source's installation-wide
			// copy, so it needs secrets.manage_global too.
			r.Route("/sources", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", src.HandleSourceList, apispec.Response([]SecretSource{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Post("/", src.HandleSourceCreate, apispec.Request(SourceRequest{}), apispec.Response(SecretSource{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Post("/sync", src.HandleSourceSync, apispec.Request(SyncRequest{}), apispec.Response(SyncResult{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Put("/{id}", src.HandleSourceUpdate, apispec.Request(SourceRequest{}), apispec.Response(SecretSource{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Delete("/{id}", src.HandleSourceDelete)
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsUse)).Post("/{id}/test", src.HandleSourceTest, apispec.Response(SourceTestResult{}))
			})
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", h.HandleList, apispec.Scoped(), apispec.Paginated(), apispec.Query("group", ""), apispec.Query("includeSystem", ""), apispec.Query("search", ""), apispec.Query("unused", "true keeps the secrets with no references and no use in 90 days."))
			// Solo reveal: reading it is a view; changing it is installation-wide and, in the handler,
			// needs a live sudo window too.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/settings", h.HandleGetSettings, apispec.Response(VaultSettings{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Put("/settings", h.HandlePutSettings, apispec.Request(VaultSettings{}), apispec.Response(VaultSettings{}))
			// The resource-side view; the handler adds the resource's own view key.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/usage", h.HandleUsage, apispec.Scoped(), apispec.Query("resourceType", "stack, container, workflow, module or link:<table>."), apispec.Query("resourceId", ""), apispec.Response([]coresecrets.Usage{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/", h.HandleCreate, apispec.Scoped(), apispec.Request(coresecrets.CreateRequest{}), apispec.Response(coresecrets.Secret{}), apispec.Describe("With generate=true, data is instead {secret, value}: the generated value is returned once, here only."))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/generate", h.HandleGenerate, apispec.Request(coresecrets.GenerateRequest{}))

			r.Route("/{id}", func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(h.secretEnvironment))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", h.HandleGet, apispec.Response(coresecrets.Secret{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Put("/", h.HandleRotate, apispec.Scoped(), apispec.Request(coresecrets.RotateRequest{}), apispec.Response(coresecrets.Secret{}), apispec.Describe("With generate=true, data is instead {secret, value}: the generated value is returned once, here only."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Patch("/", h.HandlePatch, apispec.Scoped(), apispec.Request(coresecrets.PatchRequest{}), apispec.Response(coresecrets.Secret{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsDelete)).Delete("/", h.HandleDelete, apispec.Query("force", "true deletes past live references; needs secrets.manage_global. References to removed resources never block and are pruned."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/references", h.HandleReferences)
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/impact", h.HandleImpact)
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsApply)).Post("/apply", h.HandleApply, apispec.Request(coresecrets.ApplyRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/references/prune", h.HandlePruneReferences, apispec.Request(coresecrets.ApplyRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/versions", h.HandleVersions)
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/rollback", h.HandleRollback, apispec.Scoped(), apispec.Request(coresecrets.RollbackRequest{}))
				r.With(rbac.RequireAnyPermission(app.RBACService, rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)).Post("/reveal", h.HandleReveal, apispec.Request(coresecrets.RevealRequest{}))
			})
		})
	})
}
