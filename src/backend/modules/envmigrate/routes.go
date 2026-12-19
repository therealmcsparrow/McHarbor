// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the migration routes. Every route needs environments.migrate; the service checks it
// again at both the source and the target, and each item re-checks its own keys at both.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/envmigrate", func(r *apispec.Router) {
			migrate := rbac.RequirePermission(app.RBACService, PermEnvironmentsMigrate)
			r.With(migrate).Get("/", h.HandleList, apispec.Response([]Migration{}),
				apispec.Describe("Lists environment migrations, newest first; ?env= narrows to those touching one environment."))
			r.With(migrate).Post("/plan", h.HandlePlan, apispec.Request(PlanRequest{}), apispec.Response(Migration{}),
				apispec.Describe("Dry run: inventories the source, checks the target, measures every volume and copied folder, runs a 64 MiB throughput probe and saves a planned migration. Nothing else changes."))
			r.With(migrate).Get("/{id}", h.HandleGet, apispec.Response(Migration{}),
				apispec.Describe("Returns a migration with its plan and per-item progress and verification."))
			r.With(migrate).Get("/{id}/events", h.HandleEvents, apispec.SSE(),
				apispec.Describe("Streams the migration's progress as server-sent events, in the container move's event shape plus itemId."))
			r.With(migrate).Post("/{id}/start", h.HandleStart, apispec.Response(Migration{}),
				apispec.Describe("Starts a planned migration with no blocking findings. Each item re-checks stacks.manage, containers.manage or the secrets keys at both environments."))
			r.With(migrate).Post("/{id}/pause", h.HandlePause, apispec.Response(Migration{}),
				apispec.Describe("Pauses a running migration after the stack group in flight."))
			r.With(migrate).Post("/{id}/resume", h.HandleResume, apispec.Response(Migration{}),
				apispec.Describe("Resumes a paused migration from the next unfinished item."))
			r.With(migrate).Post("/{id}/cancel", h.HandleCancel, apispec.Request(ConfirmRequest{}), apispec.Response(Migration{}),
				apispec.Describe("Cancels a migration (confirm required) and rolls back every stack and container it moved. Refused once the source containers were removed."))
			r.With(migrate).Post("/{id}/items/{itemId}/rollback", h.HandleRollbackItem, apispec.Request(ConfirmRequest{}), apispec.Response(Item{}),
				apispec.Describe("Rolls one moved stack or container back (confirm required): stop on the target, rehome back, up on the source."))
			r.With(migrate).Post("/{id}/commit/containers", h.HandleCommitContainers, apispec.Request(ConfirmRequest{}), apispec.Response(CommitResult{}),
				apispec.Describe("Removes the stopped source containers of everything that moved (compose down without volumes). Confirm required; refused while any of them runs; done only when every one is verified gone, otherwise 409 with the rows left behind. No rollback is offered afterwards."))
			r.With(migrate).Post("/{id}/commit/volumes", h.HandleCommitVolumes, apispec.Request(ConfirmRequest{}), apispec.Response(CommitResult{}),
				apispec.Describe("Removes the source volumes of everything that moved, after the containers were committed. confirmName must be the source environment's name; done only when every volume is verified gone, otherwise 409 with the rows left behind."))
			r.With(migrate).Post("/{id}/retire-check", h.HandleRetireCheck,
				apispec.Describe("Answers whether the old environment may be merged into the new one: the old containers were committed, no item ended rolled back or failed, and no container of a moved workload runs on the old host."))
			r.With(migrate).Post("/{id}/backup", h.HandleBackup, apispec.Request(BackupRequest{}), apispec.Response(ibc.UpgradeBackup{}),
				apispec.Describe("Takes an instance backup (instance_backup.manage) before the old environment is retired through the existing environment merge."))
		})
	})
}
