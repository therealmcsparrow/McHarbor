// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the configuration-as-code routes over kinds, which main.go
// builds in internal/bootstrap so this module imports none of their owners.
// Planning is read-only and takes the view key; apply takes the manage key and
// then each step's own kind key.
func Mount(app *router.AppDeps, kinds ...Kind) { MountWithOptions(app, Options{}, kinds...) }

// MountWithOptions is Mount with the environment lister and secret checker the
// service uses for env-scoped visibility and secret-reference warnings.
func MountWithOptions(app *router.AppDeps, opts Options, kinds ...Kind) {
	svc := NewService(kinds...)
	svc.SetOptions(opts)
	svc.SetRuns(NewRunStore(app.DB))
	h := NewHandler(app, svc)
	git := NewGitSync(svc, NewGitStore(app.DB), opts.Git, ownerAuthorizer(app), unattendedAuditor(app))
	git.sealed = func() bool { return app.Encryption != nil && app.Encryption.Sealed() }
	gh := &GitHandler{app: app, h: h, git: git}
	if opts.Git != nil {
		// goroutine lifecycle: Watch returns when the application's background context ends.
		go git.Watch(app.ContextOrBackground(), gitWatchInterval)
	}
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/config-sync", func(r *apispec.Router) {
			registerRunRoutes(r, h, app)
			registerGitRoutes(r, gh, app)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncView)).Get("/kinds", h.HandleKinds, apispec.Response([]KindInfo{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncView)).Get("/export", h.HandleExport,
				apispec.Query("kind", "Kinds to export (repeatable or comma-separated, by kind or folder name); all when omitted."),
				apispec.Query("format", "yaml (one multi-document stream, the default) or zip (one file per resource)."),
				apispec.Binary())
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncView)).Post("/plan", h.HandlePlan, apispec.Request(PlanRequest{}), apispec.Response(Plan{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncManage)).Post("/apply", h.HandleApply, apispec.Request(ApplyRequest{}), apispec.Response(ApplyResult{}))
		})
	})
}

// registerRunRoutes mounts the run history behind config_sync.view, the key that
// already gates plans, so a viewer sees who applied what without needing audit.view.
func registerRunRoutes(r *apispec.Router, h *Handler, app *router.AppDeps) {
	r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncView)).Get("/runs", h.HandleRuns,
		apispec.Query("mode", "plan or apply; all when omitted."),
		apispec.Query("status", "success, failed, refused or error; all when omitted."),
		apispec.Query("from", "Only runs that started at or after this RFC 3339 time."),
		apispec.Query("to", "Only runs that started at or before this RFC 3339 time."),
		apispec.Response(RunPage{}))
}
