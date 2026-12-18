// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// HandleGetSchedule returns the environment's cleanup schedule, or null when it has none.
// GET /images/cleanup-schedule?env=
func (h *Handler) HandleGetSchedule(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrImageCleanupEnvRequired)
		return
	}
	s, err := h.schedules.Get(r.Context(), envID)
	if err != nil {
		h.app.Logger.Error("read image cleanup schedule failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrImageCleanupFailed, err)
		return
	}
	response.OK(w, s)
}

// HandlePutSchedule creates or replaces the environment's cleanup schedule.
// PUT /images/cleanup-schedule?env=
func (h *Handler) HandlePutSchedule(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrImageCleanupEnvRequired)
		return
	}
	var in ScheduleInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	s, err := h.schedules.Save(r.Context(), envID, in)
	switch {
	case errors.Is(err, ErrInvalidCron):
		response.BadRequestCode(w, r, ErrImageCleanupCronInvalid)
		return
	case errors.Is(err, ErrInvalidPruneOptions):
		response.BadRequestCause(w, r, ErrImagePruneOptionsInvalid, err)
		return
	case errors.Is(err, ErrIntervalTooShort):
		response.BadRequestCode(w, r, ErrImageCleanupIntervalTooShort)
		return
	case errors.Is(err, ErrNeverRuns):
		response.BadRequestCode(w, r, ErrImageCleanupNeverRuns)
		return
	case errors.Is(err, ErrUnknownEnvironment):
		response.BadRequestCode(w, r, ErrImageCleanupEnvRequired)
		return
	case err != nil:
		h.app.Logger.Error("save image cleanup schedule failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrImageCleanupFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "cleanup_schedule_save",
		EntityType:    "image",
		EntityID:      s.ID,
		Details:       s.Cron,
		EnvironmentID: envID,
	})
	response.OK(w, s)
}

// HandleDeleteSchedule removes the environment's cleanup schedule.
// DELETE /images/cleanup-schedule?env=
func (h *Handler) HandleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrImageCleanupEnvRequired)
		return
	}
	removed, err := h.schedules.Delete(r.Context(), envID)
	if err != nil {
		h.app.Logger.Error("delete image cleanup schedule failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrImageCleanupFailed, err)
		return
	}
	if !removed {
		response.NotFoundCode(w, r, ErrImageCleanupNotFound)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "cleanup_schedule_delete",
		EntityType:    "image",
		EnvironmentID: envID,
	})
	response.OKMsg(w, r, MsgImageCleanupDeleted)
}
