// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// AuditActionSettingsUpdated is the audit action of a changed approvals setting.
const AuditActionSettingsUpdated = "approvals.settings.update"

// HandleGetSettings returns the approvals settings with their bounds.
func (h *Handler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings(r.Context())
	if err != nil {
		h.writeError(w, r, "read settings", err)
		return
	}
	response.OK(w, out)
}

// HandleUpdateSettings validates and stores the approvals settings, audited with the old and new value.
func (h *Handler) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	before, err := h.svc.Settings(r.Context())
	if err != nil {
		h.writeError(w, r, "read settings", err)
		return
	}
	out, err := h.svc.UpdateSettings(r.Context(), in)
	if errors.Is(err, ErrSettingOutOfRange) {
		response.BadRequestCode(w, r, ErrParkExpiryOutOfRange)
		return
	}
	if err != nil {
		h.writeError(w, r, "update settings", err)
		return
	}
	if h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action: AuditActionSettingsUpdated, Severity: "warning", EntityType: "setting", EntityID: SettingStepUpParkExpiry,
			EntityName:  SettingStepUpParkExpiry,
			StateBefore: fmt.Sprint(before.StepUpParkExpiryMinutes), StateAfter: fmt.Sprint(out.StepUpParkExpiryMinutes),
		})
	}
	response.OK(w, out)
}
