// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers vulnerability scan module routes with no plugin
// runtime attached.
//
// A host mounted this way lists no scanner adapters and cannot start a
// scan, which is the correct behaviour for a build with the plugin
// runtime disabled — not an error. Production wiring uses
// MountWithRuntime.
func Mount(app *router.AppDeps) {
	MountWithRuntime(app, nil)
}

// MountWithRuntime registers the module against the loaded plugin
// runtime so the `scanner-` family's engines are reachable.
//
// The /scans/adapters and /scans/configs subtrees are host-owned even
// though every engine behind them ships as a plugin: the scan ledger,
// retention and the history page are the host's, and an operator
// configuring a scanner is doing administration, not using a plugin's
// own UI.
//
// This replaced a background goroutine that polled the `scanners`
// settings category with exponential backoff, rebuilding a built-in
// registry from a Clair URL. Nothing polls now — an adapter is
// registered when its plugin loads, and a config row is read on the
// request that needs it.
func MountWithRuntime(app *router.AppDeps, runtime any) {
	configs := NewConfigService(app.DB, app.Encryption, runtime)
	// Runs here because the plugin runtime is loaded by now, so an installed engine's row is kept.
	if removed, err := configs.pruneUnusedSeedRows(context.Background()); err != nil {
		app.Logger.Warn("scans: removing unused seeded scanners failed", "error", err)
	} else if removed > 0 {
		app.Logger.Info("scans: removed scanners seeded for engines that were never installed", "count", removed)
	}
	svc := NewService(app.DB, configs, app.Logger)
	NewSBOMStore(app.DB).StartRetention(app.ContextOrBackground(), app.Logger)
	startSyftSweep(app.ContextOrBackground(), app.DB, app.DockerPool, app.Logger)
	h := &Handler{app: app, service: svc, configs: configs, sbom: NewSBOMService(app.DB, configs, app.DockerPool, app.Logger), digests: NewDigestStore(app.DB)}
	registerRoutes(app, h)
}

// registerRoutes mounts the scan routes over an assembled handler, apart from MountWithRuntime so
// a test can serve them without starting the retention and SBOM sweeps.
func registerRoutes(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/scans", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/", h.HandleList, apispec.Scoped(), apispec.Paginated(), apispec.Query("search", ""), apispec.Query("status", ""), apispec.Query("fixable", "true keeps scans with a fixable finding, false those with an unfixable one"))
			r.With(rbac.RequirePermission(app.RBACService, PermScansManage)).Post("/", h.HandleStartScan, apispec.Scoped(), apispec.Request(StartScanInput{}))
			r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/summary", h.HandleSummary, apispec.Scoped(), apispec.Query("fixable", "true or false"))

			// Digests are declared before the /{id} subtree so the word is a route, not a scan id.
			// A digest names environments and channels across the install, so reading the list and
			// the channel picker take the same global scans.digests.manage as changing one.
			r.Route("/digests", func(r *apispec.Router) {
				r.With(rbac.RequireGlobalPermission(app.RBACService, PermScansDigestsManage)).Get("/", h.HandleListDigests, apispec.Response([]Digest{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, PermScansDigestsManage)).Get("/channels", h.HandleListDigestChannels, apispec.Response([]DigestChannel{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, PermScansDigestsManage)).Post("/", h.HandleCreateDigest, apispec.Request(DigestInput{}), apispec.Response(Digest{}))
				r.Route("/{digestId}", func(r *apispec.Router) {
					r.With(rbac.RequireGlobalPermission(app.RBACService, PermScansDigestsManage)).Put("/", h.HandleUpdateDigest, apispec.Request(DigestInput{}), apispec.Response(Digest{}))
					r.With(rbac.RequireGlobalPermission(app.RBACService, PermScansDigestsManage)).Delete("/", h.HandleDeleteDigest)
				})
			})
			r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/scanners", h.HandleAvailableScanners)
			r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/by-image", h.HandleScanByImage, apispec.Scoped(), apispec.Paginated(), apispec.Query("image", ""))

			// SBOMs are keyed by image digest; the env names where the
			// reference resolves. Fleet search checks scans.view per
			// environment in the handler, because it spans all of them.
			r.Route("/sbom", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermScansManage)).Post("/", h.HandleGenerateSBOM, apispec.Scoped(), apispec.Request(GenerateSBOMInput{}), apispec.Response(SBOMRecord{}))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/capability", h.HandleSBOMCapability, apispec.Response(SBOMCapability{}))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/image", h.HandleSBOMImage, apispec.Scoped(), apispec.RequiredQuery("image", "Image reference or ID"), apispec.Response(SBOMImage{}))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/document", h.HandleSBOMDocument, apispec.Scoped(), apispec.Binary(), apispec.RequiredQuery("image", "Image reference or ID"), apispec.Query("format", "cyclonedx or spdx"))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/packages", h.HandleSBOMPackages, apispec.Scoped(), apispec.Paginated(), apispec.RequiredQuery("image", "Image reference or ID"), apispec.Query("search", ""))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/search", h.HandleSBOMSearch, apispec.RequiredQuery("q", "Package name substring"), apispec.Query("below", "Only versions below this one"), apispec.Response(SBOMSearchResult{}))
			})

			// Scanner administration.
			//
			// Reading the adapter and instance lists needs both
			// scans.view and settings.manage: the response names every
			// configured engine and its non-secret settings, which is
			// administrative configuration rather than scan data.
			// Writes and tests take settings.manage, matching the gate
			// the replaced /settings/scanners form carried.
			//
			// Both static segments are declared before the /{id}
			// subtree so chi routes /adapters and /configs rather than
			// treating either word as a scan id.
			r.With(
				rbac.RequirePermission(app.RBACService, PermScansView),
				rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage),
			).Get("/adapters", h.HandleScannerAdapters)

			r.Route("/configs", func(r *apispec.Router) {
				r.With(
					rbac.RequirePermission(app.RBACService, PermScansView),
					rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage),
				).Get("/", h.HandleScannerConfigs)
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).
					Post("/", h.HandleCreateScannerConfig, apispec.Request(saveScannerRequest{}))
				r.Route("/{id}", func(r *apispec.Router) {
					r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).
						Put("/", h.HandleSaveScannerConfig, apispec.Request(saveScannerRequest{}))
					r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).
						Post("/test", h.HandleTestScannerConfig)
					r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).
						Delete("/", h.HandleDeleteScannerConfig)
				})
			})

			r.Group(func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(h.scanEnvironment))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/{id}", h.HandleGetScan)
				r.With(rbac.RequirePermission(app.RBACService, PermScansManage)).Delete("/{id}", h.HandleDelete)
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).Delete("/", h.HandlePurge, apispec.Query("vacuum", ""))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/{id}/vulnerabilities", h.HandleGetVulnerabilities, apispec.Paginated(), apispec.Query("fixable", "true or false"))
				r.With(rbac.RequirePermission(app.RBACService, PermScansView)).Get("/{id}/sarif", h.HandleSARIF, apispec.Binary())
			})
		})
	})
}
