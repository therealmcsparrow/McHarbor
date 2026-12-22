// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// auditRestoreSealedDenied is the row a restore writes when it would open a sealed volume with the
// stored backup key for a caller the sealed view check refused.
const auditRestoreSealedDenied = "backup.restore_sealed_denied"

// storedKeyAuthorizer lets a restore open sealed entries with this instance's stored backup key
// only for a caller holding secrets.mount.view and a step-up window on the target environment.
func (h *Handler) storedKeyAuthorizer(r *http.Request) func(envID string) error {
	port := h.service.sealedSecrets()
	if port == nil {
		return nil
	}
	return func(envID string) error { return port.AuthorizeView(r, envID) }
}

// refuseSealedRestore answers a refused stored-key restore with a 403 audited against entry, and
// reports whether err was one.
func (h *Handler) refuseSealedRestore(w http.ResponseWriter, r *http.Request, entry audit.Entry, err error) bool {
	sudo := errors.Is(err, sealedsecrets.ErrSudoRequired)
	if !sudo && !errors.Is(err, sealedsecrets.ErrForbidden) {
		return false
	}
	entry.Action = auditRestoreSealedDenied
	entry.Severity = "warning"
	h.app.AuditLog.Log(r, entry)
	if sudo {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
	} else {
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
	}
	return true
}

// sealedUnlockDetail is the audit suffix naming how a restore opened its sealed volumes.
func sealedUnlockDetail(unlock string) string {
	if unlock == sealedUnlockNone {
		return ""
	}
	return " sealed_unlock=" + unlock
}
