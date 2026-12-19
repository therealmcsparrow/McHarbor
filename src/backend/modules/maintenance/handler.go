// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the maintenance routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler builds the handler over svc.
func NewHandler(app *router.AppDeps, svc *Service) *Handler {
	return &Handler{app: app, svc: svc}
}

func actorOf(user *auth.User) Actor { return Actor{ID: user.ID, Username: user.Username} }

// fail maps a service error to an i18n response; the real error is logged, never returned raw.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, err error, fallback i18n.MsgCode) {
	switch {
	case errors.Is(err, ErrEnvNotFound):
		response.NotFoundCode(w, r, ErrMaintenanceEnvNotFound)
	case errors.Is(err, ErrInvalidUntil):
		response.BadRequestCode(w, r, ErrMaintenanceInvalidUntil)
	case errors.Is(err, ErrInvalidCron):
		response.BadRequestCode(w, r, ErrMaintenanceInvalidCron)
	case errors.Is(err, ErrInvalidLength):
		response.BadRequestCode(w, r, ErrMaintenanceInvalidLength)
	case errors.Is(err, ErrReasonTooLong):
		response.BadRequestCode(w, r, ErrMaintenanceReasonTooLong)
	case errors.Is(err, ErrNotActive):
		response.ConflictCode(w, r, ErrMaintenanceNotActive)
	case errors.Is(err, ErrWindowNotFound):
		response.NotFoundCode(w, r, ErrMaintenanceWindowNotFound)
	default:
		h.app.Logger.Error("maintenance: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// HandleList returns the environments in maintenance that the caller may view.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	all, err := h.svc.List(r.Context())
	if err != nil {
		h.fail(w, r, "list", err, ErrMaintenanceSaveFailed)
		return
	}
	visible := make([]State, 0, len(all))
	for _, st := range all {
		ok, err := h.app.RBACService.HasPermissionUnlessDenied(r.Context(), user.ID, st.EnvironmentID, rbac.PermEnvironmentsView)
		if err == nil && ok {
			visible = append(visible, st)
		}
	}
	response.OK(w, visible)
}

// HandleHistory pages the maintenance periods of the environments the caller may view.
func (h *Handler) HandleHistory(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	from, to, err := ParseRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		response.BadRequestCode(w, r, ErrMaintenanceInvalidRange)
		return
	}
	envs, err := h.svc.HistoryEnvironments(r.Context())
	if err != nil {
		h.fail(w, r, "history", err, ErrMaintenanceSaveFailed)
		return
	}
	only := response.ParseEnvID(r)
	allowed := make([]string, 0, len(envs))
	for _, id := range envs {
		if only != "" && id != only {
			continue
		}
		ok, err := h.app.RBACService.HasPermissionUnlessDenied(r.Context(), user.ID, id, rbac.PermEnvironmentsView)
		if err == nil && ok {
			allowed = append(allowed, id)
		}
	}
	page, perPage := response.ParsePagination(r)
	out, err := h.svc.History(r.Context(), HistoryFilter{From: from, To: to, EnvIDs: allowed, Limit: perPage, Offset: (page - 1) * perPage})
	if err != nil {
		h.fail(w, r, "history", err, ErrMaintenanceSaveFailed)
		return
	}
	response.OK(w, out)
}

// HandleGet returns one environment's maintenance state; data is null when it is not in maintenance.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Get(r.Context(), chi.URLParam(r, "envId"))
	if err != nil {
		h.fail(w, r, "get", err, ErrMaintenanceSaveFailed)
		return
	}
	response.OK(w, st)
}

// HandleEnter starts or updates maintenance, running the drain first when asked.
func (h *Handler) HandleEnter(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var req EnterRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	envID := chi.URLParam(r, "envId")
	st, err := h.svc.Enter(r.Context(), actorOf(user), user, envID, req)
	if err != nil {
		h.fail(w, r, "enter", err, ErrMaintenanceSaveFailed)
		return
	}
	severity := "info"
	details := fmt.Sprintf("%s put %s into maintenance: %s", user.Username, st.EnvironmentName, st.Reason)
	if st.Until != "" {
		details += " (until " + st.Until + ")"
	}
	if st.DrainReport != nil {
		details += fmt.Sprintf("; drain moved %d, %d could not move", st.DrainReport.Moves(), st.DrainReport.Failures())
		if st.DrainReport.Failures() > 0 {
			severity = "warning"
		}
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "maintenance_enter", Severity: severity, EntityType: "environment", EntityID: envID,
		EntityName: st.EnvironmentName, EnvironmentID: envID, Details: details,
	})
	response.OK(w, st)
}

// exitResult is the answer of an exit that ran a restore, so the operator sees what came back.
type exitResult struct {
	Message       string       `json:"message"`
	RestoreReport *DrainReport `json:"restoreReport"`
}

// HandleExit takes an environment out of maintenance.
func (h *Handler) HandleExit(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	envID := chi.URLParam(r, "envId")
	prior, err := h.svc.Exit(r.Context(), actorOf(user), envID)
	if err != nil {
		h.fail(w, r, "exit", err, ErrMaintenanceSaveFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "maintenance_exit", Severity: "info", EntityType: "environment", EntityID: envID,
		EntityName: prior.EnvironmentName, EnvironmentID: envID,
		Details: fmt.Sprintf("%s ended maintenance on %s", user.Username, prior.EnvironmentName),
	})
	if prior.RestoreReport != nil {
		entry := RestoreAuditEntry(*prior)
		entry.Details = fmt.Sprintf("%s ended maintenance on %s; restored %d, %d could not be restored", user.Username, prior.EnvironmentName, prior.RestoreReport.Moves(), prior.RestoreReport.Failures())
		h.app.AuditLog.Log(r, entry)
		response.OK(w, exitResult{Message: i18n.T(i18n.FromContext(r.Context()), MsgMaintenanceEnded), RestoreReport: prior.RestoreReport})
		return
	}
	response.OKMsg(w, r, MsgMaintenanceEnded)
}

// HandleDrainPlan previews what every declaring plugin would move off the environment.
func (h *Handler) HandleDrainPlan(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	response.OK(w, h.svc.Drainer().Plan(r.Context(), chi.URLParam(r, "envId"), user))
}

// HandleDrain re-runs the drain for an environment already in maintenance.
func (h *Handler) HandleDrain(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	envID := chi.URLParam(r, "envId")
	report, err := h.svc.RunDrain(r.Context(), user, envID)
	if err != nil {
		h.fail(w, r, "drain", err, ErrMaintenanceDrainFailed)
		return
	}
	severity := "info"
	if report.Failures() > 0 {
		severity = "warning"
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "maintenance_drain", Severity: severity, EntityType: "environment", EntityID: envID, EnvironmentID: envID,
		Details: fmt.Sprintf("%s ran the maintenance drain: moved %d, %d could not move", user.Username, report.Moves(), report.Failures()),
	})
	response.OK(w, report)
}

// HandleWindows lists an environment's scheduled windows.
func (h *Handler) HandleWindows(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Windows(r.Context(), chi.URLParam(r, "envId"))
	if err != nil {
		h.fail(w, r, "list windows", err, ErrMaintenanceSaveFailed)
		return
	}
	response.OK(w, list)
}

// HandleCreateWindow adds a scheduled window.
func (h *Handler) HandleCreateWindow(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var req WindowRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	envID := chi.URLParam(r, "envId")
	win, err := h.svc.CreateWindow(r.Context(), actorOf(user), envID, req)
	if err != nil {
		h.fail(w, r, "create window", err, ErrMaintenanceSaveFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "maintenance_window_create", Severity: "info", EntityType: "maintenance_window", EntityID: win.ID,
		EntityName: win.Name, EnvironmentID: envID,
		Details: fmt.Sprintf("%s scheduled maintenance window %q (%s, %d min)", user.Username, win.Name, win.Cron, win.DurationMinutes),
	})
	response.Created(w, win)
}

// HandleDeleteWindow removes a scheduled window.
func (h *Handler) HandleDeleteWindow(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	envID, id := chi.URLParam(r, "envId"), chi.URLParam(r, "windowId")
	if err := h.svc.DeleteWindow(r.Context(), envID, id); err != nil {
		h.fail(w, r, "delete window", err, ErrMaintenanceSaveFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "maintenance_window_delete", Severity: "info", EntityType: "maintenance_window", EntityID: id, EnvironmentID: envID,
		Details: fmt.Sprintf("%s deleted maintenance window %s", user.Username, id),
	})
	response.NoContent(w)
}
