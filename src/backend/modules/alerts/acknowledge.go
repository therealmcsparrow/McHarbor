// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// AcknowledgeInput names the firing state to acknowledge: the rule comes from the path.
type AcknowledgeInput struct {
	EnvironmentID string `json:"environmentId"`
	SubjectID     string `json:"subjectId"`
}

// Acknowledge marks one firing state as taken, which stops cooldown re-notification. It reports false
// when the state is not firing, so a stale push action cannot pretend to have done something.
func (s *Service) Acknowledge(ctx context.Context, alertID, environmentID, subjectID, by string) (bool, error) {
	key := stateKey(alertID, environmentID, subjectID)
	res, err := s.db.ExecContext(ctx,
		`UPDATE alert_states SET acknowledged_at = ?, acknowledged_by = ? WHERE state_key = ? AND active = 1`,
		time.Now().UTC().Format(time.RFC3339), by, key)
	if err != nil {
		return false, fmt.Errorf("acknowledging alert state: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return false, nil
	}
	NoteAcknowledged(key)
	return true, nil
}

// HandleAcknowledge acknowledges a firing alert for one subject; the push notification's Acknowledge
// action and the on-call inbox both call it.
func (h *Handler) HandleAcknowledge(w http.ResponseWriter, r *http.Request) {
	user := coreauth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in AcknowledgeInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	id := chi.URLParam(r, "id")
	in.EnvironmentID = strings.TrimSpace(in.EnvironmentID)
	in.SubjectID = strings.TrimSpace(in.SubjectID)
	if in.EnvironmentID == "" || in.SubjectID == "" {
		response.BadRequestCode(w, r, ErrAlertAckInvalid)
		return
	}
	// alerts.acknowledge sits under alerts.manage: a deny on manage, whenever it was written, holds here.
	denied, err := h.app.RBACService.ExplicitlyDenied(r, user.ID, rbac.PermAlertsManage, response.ParseEnvID(r), in.EnvironmentID)
	if err != nil {
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if denied {
		h.app.RBACService.RecordDenied(r, user, PermAlertsAcknowledge, in.EnvironmentID)
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		return
	}
	ok, err := h.service.Acknowledge(r.Context(), id, in.EnvironmentID, in.SubjectID, user.ID)
	if err != nil {
		h.app.Logger.Error("alerts: acknowledge error", "error", err, "id", id, "environment", in.EnvironmentID)
		response.InternalErrorCause(w, r, ErrAlertAckFailed, err)
		return
	}
	if !ok {
		response.ConflictCode(w, r, ErrAlertAckNotFiring)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "alert.acknowledged",
		EntityType:    "alert",
		EntityID:      id,
		EntityName:    in.SubjectID,
		EnvironmentID: in.EnvironmentID,
	})
	response.OK(w, map[string]bool{"acknowledged": true})
}
