// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package dashboard aggregates Docker resource counts and host metric history into the figures the dashboard page and its widgets render.
package dashboard

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler holds dependencies for dashboard HTTP handlers.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler creates a new dashboard handler.
func NewHandler(app *router.AppDeps) *Handler {
	svc := NewService(app.DB, app.DockerPool)
	return &Handler{app: app, service: svc}
}

// HandleStats returns overall Docker resource counts.
func (h *Handler) HandleStats(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	envID := response.ParseEnvID(r)
	stats, err := h.service.Stats(r.Context(), envID)
	if err != nil {
		h.app.Logger.Error("failed to get dashboard stats", "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	envIDs := []string{envID}
	if envID == "" {
		if envIDs, err = h.service.EnvironmentIDs(r.Context()); err != nil {
			h.app.Logger.Warn("dashboard: listing environments for the stack count", "error", err)
		}
	}
	stats.Stacks, _ = h.visibleStacks(r.Context(), user.ID, envIDs)

	response.OK(w, stats)
}

// HandleSummary returns the estate-wide counts behind the dashboard page head.
//
// Each figure is computed only over the environments this caller may read, and
// a resource they cannot read is left out of the response entirely.
func (h *Handler) HandleSummary(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	ctx := r.Context()
	ids, err := h.service.EnvironmentIDs(ctx)
	if err != nil {
		h.app.Logger.Error("dashboard: listing environments for summary", "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}

	visible := make([]string, 0, len(ids))
	for _, id := range ids {
		if h.allows(ctx, user.ID, id, rbac.PermEnvironmentsView) {
			visible = append(visible, id)
		}
	}

	wantContainers := false
	for _, id := range visible {
		if !wantContainers && h.allows(ctx, user.ID, id, rbac.PermContainersView) {
			wantContainers = true
		}
	}

	var stacks *int
	if n, may := h.visibleStacks(ctx, user.ID, visible); may {
		stacks = &n
	}
	response.OK(w, h.service.Summary(ctx, visible, wantContainers, stacks))
}

// visibleStacks counts the stacks userID may see across envIDs, by the rule the Stacks page lists
// them with, and reports whether they may see any environment's stacks at all. A stack no
// environment claims counts once. A failed lookup counts nothing, so it can never reveal more.
func (h *Handler) visibleStacks(ctx context.Context, userID string, envIDs []string) (count int, may bool) {
	byEnv, err := h.service.stackNames(ctx)
	if err != nil {
		h.app.Logger.Warn("dashboard: counting stacks failed", "error", err)
		return 0, false
	}
	unclaimed := map[string]bool{}
	for _, id := range envIDs {
		own := byEnv[id]
		for i, names := range [][]string{own, byEnv[""]} {
			seen, err := h.app.RBACService.VisibleStackNames(ctx, userID, id, rbac.PermStacksView, names)
			if err != nil {
				h.app.Logger.Warn("dashboard: stack permission check failed", "env", id, "error", err)
				continue
			}
			if i == 0 {
				count += len(seen)
				continue
			}
			for _, n := range seen {
				unclaimed[n] = true
			}
		}
		may = may || h.allows(ctx, userID, id, rbac.PermStacksView)
	}
	count += len(unclaimed)
	return count, may || count > 0
}

// allows reports whether the user holds perm on envID, treating a lookup
// failure as denial so a broken check can never widen what is counted.
func (h *Handler) allows(ctx context.Context, userID, envID string, perm rbac.Permission) bool {
	if h.app.RBACService == nil {
		return true
	}
	ok, err := h.app.RBACService.HasPermissionUnlessDenied(ctx, userID, envID, perm)
	if err != nil {
		h.app.Logger.Warn("dashboard: permission check failed", "env", envID, "permission", perm, "error", err)
		return false
	}
	return ok
}
