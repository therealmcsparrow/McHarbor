// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the import routes. Every route needs imports.manage; a folder scan checks it
// at the environment it reads, and apply re-checks each item's own keys at its target.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/imports", func(r *apispec.Router) {
			manage := rbac.RequirePermission(app.RBACService, PermImportsManage)
			r.With(manage).Get("/", h.HandleList, apispec.Response([]Session{}),
				apispec.Describe("Lists import sessions, newest first. A session expires 24 hours after its last change."))
			r.With(manage).Get("/detect/{kind}", h.HandleDetect, apispec.Scoped(), apispec.Response(Detection{}),
				apispec.Describe("Finds the Dockge or Arcane container on the environment and reports its version and the host folders its stacks live in, for the operator to confirm before a scan."))
			r.With(manage).Post("/scan/portainer", h.HandleScanPortainer, apispec.Request(ScanRequest{}), apispec.Response(Session{}),
				apispec.Describe("Reads stacks, endpoints and registries from a Portainer 2.x API with an access token used for this scan only. Registries arrive needing their password, because the API never returns one."))
			r.With(manage, middleware.LiftBodyCap, middleware.MaxBodySize(maxUploadBytes+1<<20)).Post("/scan/portainer-backup", h.HandleScanPortainerBackup, apispec.Response(Session{}),
				apispec.Describe("Reads an uploaded Portainer backup (multipart: file, password, secretKey) as a stream, never extracted: 256 MiB upload, 1 GiB unpacked, 50,000 entries, 30 s. An encrypted portainer.edb needs the Portainer secret key."))
			r.With(manage).Post("/scan/{kind}", h.HandleScanFolder, apispec.Scoped(), apispec.Request(ScanRequest{}), apispec.Response(Session{}),
				apispec.Describe("Reads the Dockge or Arcane stacks folders on the environment through read-only helpers. Given roots are read directly and audited as a host-path read."))
			r.With(manage).Get("/{id}", h.HandleGet, apispec.Response(SessionDetail{}),
				apispec.Describe("Returns a session with every stack and registry, its findings and choices. Credential-looking values are masked and registry passwords are never returned."))
			r.With(manage).Put("/{id}/items/{itemId}", h.HandleUpdateItem, apispec.Request(ItemUpdate{}),
				apispec.Describe("Saves one item's review: decision, target environment, name, vault rows, mount choices, Git mode, a registry's password, or a Swarm or Kubernetes stack's provider, cluster and namespace."))
			r.With(manage).Post("/{id}/apply", h.HandleApply, apispec.Request(ApplyRequest{}), apispec.Response(ApplyResult{}),
				apispec.Describe("Creates the approved stacks (stopped) and registries. Each item re-checks stacks.manage, secrets.manage and secrets.use, or registry.manage, and each stack is all or nothing. A Swarm or Kubernetes stack is recorded, not deployed, in the plugin chosen from the stack-import providers, re-checking that plugin's own import key. Nothing is deployed."))
			r.With(manage).Delete("/{id}", h.HandleDiscard,
				apispec.Describe("Discards a session and purges its staged files and credentials."))
		})
	})
}
