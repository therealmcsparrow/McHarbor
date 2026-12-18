// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers volume module routes (all protected).
func Mount(app *router.AppDeps) {
	mountRoutes(app, NewHandler(app))
}

// mountRoutes registers h's routes; tests hand in a handler whose file service runs on a fake daemon.
func mountRoutes(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/volumes", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermVolumesView)).Get("/", h.HandleList, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermVolumesManage)).Post("/", h.HandleCreate, apispec.Scoped(), apispec.Request(CreateRequest{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermVolumesManage)).Post("/prune", h.HandlePrune, apispec.Scoped())

			r.Route("/{name}", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermVolumesView)).Get("/", h.HandleInspect, apispec.Scoped())
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermVolumesDelete)).Delete("/", h.HandleRemove, apispec.Scoped(),
					apispec.Query("force", "Remove the volume even when it is in use."))
				r.Route("/files", func(r *apispec.Router) { mountFileRoutes(app, h, r) })
			})
		})
	})
}

// mountFileRoutes registers the file browser under /volumes/{name}/files.
func mountFileRoutes(app *router.AppDeps, h *Handler, r *apispec.Router) {
	browse := rbac.RequirePermission(app.RBACService, PermVolumesBrowse)
	write := rbac.RequirePermission(app.RBACService, PermVolumesWrite)
	limit := middleware.RateLimit(downloadsPerMinute, fileRateKey)
	listLimit := middleware.RateLimit(listingsPerMinute, fileRateKey)
	path := "Path relative to the volume root; empty for the root."

	r.With(browse, listLimit).Get("/", h.HandleFilesList, apispec.Scoped(), apispec.Query("path", path), apispec.Response(FileListing{}))
	r.With(browse, limit).Get("/download", h.HandleFilesDownload, apispec.Scoped(), apispec.Binary(), apispec.Query("path", path))
	r.With(browse, limit).Get("/content", h.HandleFilesContent, apispec.Scoped(), apispec.Query("path", path), apispec.Response(TextFile{}))
	r.With(write).Put("/content", h.HandleFilesSave, apispec.Scoped(), apispec.Request(FileWriteRequest{}))
	// The /api body cap is 8 MiB; an upload bounds itself at 512 MiB (maxUploadBytes) instead.
	r.With(write, middleware.LiftBodyCap).Post("/upload", h.HandleFilesUpload, apispec.Scoped(), apispec.Query("path", "Folder to upload into."),
		apispec.Query("overwrite", "Replace files that already exist."), apispec.Response(UploadResult{}))
	r.With(write).Post("/folders", h.HandleFilesMkdir, apispec.Scoped(), apispec.Request(FilePathRequest{}))
	r.With(write).Post("/rename", h.HandleFilesRename, apispec.Scoped(), apispec.Request(FileRenameRequest{}))
	r.With(write).Delete("/", h.HandleFilesDelete, apispec.Scoped(), apispec.Query("path", path))
}
