// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers /data-root on the protected router.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		MountRoutes(r, app, h)
	})
}

// MountRoutes declares the routes on r; split from Mount so tests serve the real table with
// the real RBAC middleware in front. Setting a root takes environments.manage granted globally,
// because the path decides where every later workload on that host writes; planning a move also
// takes data_root.move, and reading moves or old copies takes the global grant too, since they
// reveal paths, sizes and errors.
func MountRoutes(r *apispec.Router, app *router.AppDeps, h *Handler) {
	view := rbac.RequirePermission(app.RBACService, rbac.PermEnvironmentsView)
	manage := rbac.RequireGlobalPermission(app.RBACService, rbac.PermEnvironmentsManage) // global-gate: the data root decides where every later workload on the host writes
	move := rbac.RequireGlobalPermission(app.RBACService, PermDataRootMove)
	browse := rbac.RequirePermission(app.RBACService, PermDataRootBrowse)
	r.Route("/data-root", func(r *apispec.Router) {
		r.Route("/{envId}", func(r *apispec.Router) {
			r.Use(rbac.PinEnvToPath("envId"))
			r.With(browse).Get("/browse", h.HandleBrowse,
				apispec.Summary("List the folders inside a path on an environment's host"),
				apispec.Describe("Read-only folder picker for host-path fields: returns sub-folder names (symlinks that lead to a folder are marked link), never files or contents, at most 500 per folder (truncated). An empty path opens the data root, or / when none is set. containerView is true when the agent runs in a container and sees its own filesystem. Agents older than this op answer 409 err.data_root.browse_unavailable."),
				apispec.Query("path", "Absolute folder to list; empty opens the data root"),
				apispec.Scoped(),
				apispec.Response(BrowseResult{}))
			r.With(view).Get("/", h.HandleGet,
				apispec.Summary("Read an environment's data root"),
				apispec.Describe("Root, grace hours, the agent's suggestion and what the host applies. supported is false with a reason (connection_type, agent_offline, agent_unsupported) where no root can be set."),
				apispec.Response(Settings{}))
			r.With(manage).Put("/", h.HandlePut,
				apispec.Summary("Set or clear an environment's data root"),
				apispec.Describe("Needs environments.manage granted globally. The host validates the path first and stores the resolved path; an empty dataRoot clears it. Warnings need acknowledgeWarnings=true (409 err.data_root.warnings_not_acknowledged). A failed check answers 400 with the validation in data. Audited as environment.data_root.changed at warning severity."),
				apispec.Request(SettingsUpdate{}),
				apispec.Response(Settings{}))
			r.With(manage).Post("/validate", h.HandleValidate,
				apispec.Summary("Check a candidate data root on the environment's host"),
				apispec.Describe("Read-only: runs every check of the validation list and returns each finding; nothing is stored."),
				apispec.Request(Candidate{}),
				apispec.Response(ValidateResult{}))
			r.With(manage, move).Post("/move-plan", h.HandleMovePlan,
				apispec.Summary("Plan moving an environment's workloads to a new data root"),
				apispec.Describe("Read-only: needs environments.manage and data_root.move, both granted globally, because the plan reveals every workload's path and size. Validates toRoot, lists every workload under the current root with its folder, size, downtime at the measured throughput and, where it cannot move, why (notMovable); named volumes are listed as staying. Ticked items must fit in free space / 1.2, or the answer is 409 err.data_root.no_space with the plan in data."),
				apispec.Request(MovePlanInput{}),
				apispec.Response(MovePlan{}))
			r.With(manage, move).Post("/moves", h.HandleStartMove,
				apispec.Summary("Start moving an environment's workloads to a new data root"),
				apispec.Describe("Needs data_root.move and environments.manage, both granted globally, and a live step-up window for scope data_root.move (403 err.auth.sudo_required otherwise). An API key cannot hold a window: its call is parked as a pending approval instead and answers 202 err.data_root.step_up_parked with data {reason: approval_required, approvalId, category, stepUpScope, requiredApprovers, expiresAt}; an approver holding data_root.move approves it inside their own step-up window, the requester runs it once with POST /api/approvals/{id}/execute, and that one replay passes the step-up check. Re-plans the ticked items exactly as move-plan does, commits toRoot as the root at once, then moves each ticked workload in turn: stop, copy, verify, seal, repoint, start and a 30-minute health window; a failing workload is rolled back and the move continues. graceHours (0-720) overrides the environment's grace for this move. Answers 202 with the move id. Audited as data_root.move.started plus one data_root.move.workload row per item, at warning severity."),
				apispec.Request(MoveStartInput{}),
				apispec.Response(MoveStarted{}))
			r.With(manage).Get("/moves", h.HandleListMoves,
				apispec.Summary("List an environment's data root moves"),
				apispec.Describe("Needs environments.manage granted globally, because a move reveals every workload's paths, sizes and errors. Newest first, paginated with page and per_page (default 25, max 1000); X-Total-Count carries the total. Each move carries its items with phase, health window, delete time and, when one failed, its reason."),
				apispec.Response([]MoveView{}))
			r.With(manage).Get("/moves/{moveId}", h.HandleGetMove,
				apispec.Summary("Read one data root move with its items"),
				apispec.Describe("Needs environments.manage granted globally, as the move list does."),
				apispec.Response(MoveView{}))
			r.With(manage).Get("/old-copies", h.HandleOldCopies,
				apispec.Summary("List the old copies a data root move left on disk"),
				apispec.Describe("Needs environments.manage granted globally. Every move item of the environment whose old copy is still on disk (switched until deleted, kept, and failed items the switch was reached for), newest move first, paginated with page and per_page (default 25, max 1000); X-Total-Count carries the total. Feeds the Storage cleanup list."),
				apispec.Response([]MoveItemView{}))
			r.With(move).Post("/moves/{moveId}/items/{itemId}/keep", h.HandleKeepItem,
				apispec.Summary("Keep an old copy instead of deleting it after the grace period"),
				apispec.Describe("Needs data_root.move granted globally. Only an item in grace (or healthy) can be kept; 409 err.data_root.item_not_keepable otherwise. The copy stays on disk and in the Storage cleanup list. Audited as data_root.old_copy.kept."),
				apispec.Response(MoveItemView{}))
			r.With(move).Post("/moves/{moveId}/items/{itemId}/delete-now", h.HandleDeleteItemNow,
				apispec.Summary("Delete an old copy now"),
				apispec.Describe("Needs data_root.move granted globally and a live step-up window for scope data_root.move (403 err.auth.sudo_required otherwise). An API key cannot hold a window: its call is parked as a pending approval instead and answers 202 err.data_root.step_up_parked with data {reason: approval_required, approvalId, category, stepUpScope, requiredApprovers, expiresAt}; an approver holding data_root.move approves it inside their own step-up window, the requester runs it once with POST /api/approvals/{id}/execute, and that one replay passes the step-up check. Skips the rest of the grace period, or deletes a kept copy or one a failed item still holds (409 err.data_root.item_not_deletable otherwise, or while a delete of it runs). Answers 202 with the item at once; the delete gates (manifest, committed paths, nothing binding the old copy, a fresh backup when the workload has a plan) and the delete run in the background, and the item's phase (backing_up, deleting, done) shows the progress. A failing gate keeps the copy (phase kept) with its reason. One data_root.old_copy.deleted warning audit row with the manifest SHA-256 is written before the files go."),
				apispec.Response(MoveItemView{}))
		})
	})
}
