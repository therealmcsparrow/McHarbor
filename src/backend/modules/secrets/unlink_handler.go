// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// HandleUnlinkReference clears the credential link one reference records, so the field stops
// resolving this secret. It leaves the field without a credential until one is set again, which
// is why the Policy tab asks first. A reference that is not a credential link answers 400.
// DELETE /api/secrets/{id}/references/{refId}
func (h *Handler) HandleUnlinkReference(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	sec, ok := h.loadSecret(w, r, "unlink reference", coresecrets.ActionManage, ErrSecretUnlinkFailed)
	if !ok {
		return
	}
	ref, err := h.service.UnlinkReference(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "refId"))
	switch {
	case errors.Is(err, coresecrets.ErrReferenceNotFound):
		response.NotFoundCode(w, r, ErrSecretReferenceNotFound)
		return
	case errors.Is(err, coresecrets.ErrNotLinkable):
		response.BadRequestCode(w, r, ErrSecretReferenceNotLink)
		return
	case err != nil:
		h.respondServiceError(w, r, "unlink reference", err, ErrSecretUnlinkFailed)
		return
	}

	field := ""
	if ref.Field != nil {
		field = *ref.Field
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "unlink_secret_reference",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "resource=" + ref.ResourceType + "/" + ref.ResourceID + " field=" + field,
	})
	response.OK(w, map[string]bool{"unlinked": true})
}
