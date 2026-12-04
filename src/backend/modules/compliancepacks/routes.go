// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliancepacks

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// RoleName is the singleton role the scheduler leases. It matches
// cluster.RoleCompliancePacks, kept as a string here so this module does not have
// to import the cluster package to name its own job.
const RoleName = "compliance-packs"

// Mount registers the pack routes and starts the daily sweep. Reads take
// compliance.view, the same key as the posture dashboard; starting a run takes
// compliance.manage, because a run reaches out to a live Docker daemon and
// reading a computed posture never does. A nil sbom reports SBOM coverage as unknown;
// a nil coord runs the sweep on every node, the single-node behaviour.
func Mount(app *router.AppDeps, sbom SBOMCoverage, coord coordc.Leader) {
	svc := NewService(app.DB, app.Logger)
	gatherer := NewGatherer(app.DockerPool, app.DB, app.Logger).WithSBOMCoverage(func() SBOMCoverage { return sbom })
	runner := NewRunner(svc, gatherer, app.Logger)
	h := &handler{app: app, svc: svc, runner: runner}

	scheduler := NewScheduler(runner, svc, app.DB, coord, RoleName, app.Logger)
	go scheduler.Start(app.ContextOrBackground())

	view := rbac.RequirePermission(app.RBACService, rbac.PermComplianceView)
	manage := rbac.RequirePermission(app.RBACService, PermComplianceManage)
	attest := rbac.RequireGlobalPermission(app.RBACService, PermComplianceAttest)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		registerAttestationRoutes(r, h, view, attest)
		r.Route("/compliance/packs", func(r *apispec.Router) {
			r.With(view).Get("/", h.handleList,
				apispec.Response([]PackSummary{}))
			r.With(view).Get("/runs/{id}", h.handleRunDetail,
				apispec.Response(RunDetail{}))
			r.With(view).Get("/{framework}/runs", h.handleListRuns,
				apispec.Response([]Run{}))
			r.With(manage).Post("/{framework}/run", h.handleStartRun,
				apispec.Query("env", "Environment to check; empty means the default environment"),
				apispec.Response(StartedRun{}))
		})
	})
}
