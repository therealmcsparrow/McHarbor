// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// RunStartResult answers a run-now request; Started is false when a run of the
// policy was already in progress, which is not an error.
type RunStartResult struct {
	Started        bool `json:"started"`
	AlreadyRunning bool `json:"alreadyRunning"`
}

// HandleGetRunner returns the master switch for scheduled container updates.
func (h *Handler) HandleGetRunner(w http.ResponseWriter, r *http.Request) {
	enabled, err := runnerEnabled(r.Context(), h.app.DB)
	if err != nil {
		h.app.Logger.Error("updates: reading the runner switch", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	response.OK(w, RunnerSettings{Enabled: enabled, Attached: h.runner != nil})
}

// HandlePutRunner turns scheduled container updates on or off.
func (h *Handler) HandlePutRunner(w http.ResponseWriter, r *http.Request) {
	var in RunnerSettings
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := setRunnerEnabled(r.Context(), h.app.DB, in.Enabled); err != nil {
		h.app.Logger.Error("updates: saving the runner switch", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateRunnerSaveFailed, err)
		return
	}
	state := "off"
	if in.Enabled {
		state = "on"
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "container_update.runner", Severity: "warning", EntityType: "settings",
		EntityName: containerUpdateRunnerKey, Details: "scheduled container updates turned " + state,
	})
	response.OK(w, RunnerSettings{Enabled: in.Enabled, Attached: h.runner != nil})
}

// HandleRunNow starts one run of a policy at once, whatever the master switch
// says: an operator pressing the button has decided for this run.
func (h *Handler) HandleRunNow(w http.ResponseWriter, r *http.Request) {
	if h.runner == nil {
		response.ServiceUnavailableCause(w, r, ErrUpdateRunnerUnavailable, ErrRunnerNotWired)
		return
	}
	id := chi.URLParam(r, "id")
	policy, err := h.service.ByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("updates: loading the policy to run", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	if policy == nil {
		response.NotFoundCode(w, r, ErrUpdateNotFound)
		return
	}
	started := h.runner.StartRun(h.app.ContextOrBackground(), *policy, "manual") //nolint:contextcheck // the run outlives the request that started it
	if started {
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "container_update.run", Severity: "info", EntityType: "update_policy",
			EntityID: policy.ID, EntityName: policy.Name,
		})
	}
	response.OK(w, RunStartResult{Started: started, AlreadyRunning: !started})
}

// HandleApplyOverride applies an update a gate held back, on purpose and audited
// at warning: it is the one path that installs an image a check refused.
func (h *Handler) HandleApplyOverride(w http.ResponseWriter, r *http.Request) {
	if h.runner == nil {
		response.ServiceUnavailableCause(w, r, ErrUpdateRunnerUnavailable, ErrRunnerNotWired)
		return
	}
	id, historyID := chi.URLParam(r, "id"), chi.URLParam(r, "historyId")
	policy, err := h.service.ByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("updates: loading the policy to override", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	if policy == nil {
		response.NotFoundCode(w, r, ErrUpdateNotFound)
		return
	}
	username := ""
	if u := auth.UserFromContext(r.Context()); u != nil {
		username = u.Username
	}
	// The pull, recreate and health wait can outlast the server's write timeout.
	deadline := time.Now().Add(targetTimeout(applyOptions(*policy)) + time.Minute)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.app.Logger.Warn("updates: extending the override's write deadline failed", "error", err)
	}
	row, err := h.runner.ApplyOverride(r.Context(), *policy, historyID, username)
	switch {
	case errors.Is(err, ErrRolledBack):
		h.app.Logger.Warn("updates: override rolled back", "error", err, "policy", id, "history", historyID)
		response.ConflictCause(w, r, ErrUpdateRolledBack, err)
	case errors.Is(err, errHistoryNotFound):
		response.NotFoundCode(w, r, ErrUpdateHistoryNotFound)
	case errors.Is(err, ErrNotOverridable):
		response.ConflictCode(w, r, ErrUpdateNotOverridable)
	case errors.Is(err, ErrNothingToApply):
		response.ConflictCode(w, r, ErrUpdateNothingToApply)
	case err != nil:
		h.app.Logger.Error("updates: override failed", "error", err, "policy", id, "history", historyID)
		response.InternalErrorCause(w, r, ErrUpdateOverrideFailed, err)
	default:
		envID := ""
		if row.Detail != nil {
			envID = row.Detail.EnvironmentID
		}
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "container_update.override", Severity: "warning", EntityType: "container",
			EntityName: row.Container, EnvironmentID: envID,
			Details: "applied " + row.NewImage + " past the gates of policy " + policy.Name,
		})
		response.OK(w, row)
	}
}
