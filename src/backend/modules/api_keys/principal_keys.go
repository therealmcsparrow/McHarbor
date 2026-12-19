// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// principalTarget resolves {id} to a service principal. A missing user is a 404 and
// a person is a 400, so these routes can never mint or manage a key for a human
// account. It writes the error response itself and returns ok=false to stop.
func (h *Handler) principalTarget(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	kind, found, err := h.svc.PrincipalKind(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("api_keys: principal lookup failed", "error", err, "targetUserId", id)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return "", false
	}
	if !found {
		response.NotFoundCode(w, r, i18n.ErrUserNotFound)
		return "", false
	}
	if kind != rbac.PrincipalKindService {
		response.BadRequestCode(w, r, ErrAPIKeyPrincipalNotService)
		return "", false
	}
	return id, true
}

// HandleCreateForPrincipal mints an API key owned by a service principal and returns
// the plaintext once. Grants are validated against the principal's own roles, not the
// caller's, so the key can never carry more than the principal holds.
func (h *Handler) HandleCreateForPrincipal(w http.ResponseWriter, r *http.Request) {
	if auth.UserFromContext(r.Context()) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}

	var input CreateAPIKeyInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		response.BadRequestCode(w, r, ErrAPIKeyNameRequired)
		return
	}
	input.RoleIDs = nonNil(input.RoleIDs)
	input.Scopes = nonNil(input.Scopes)
	input.EnvironmentIDs = nonNil(input.EnvironmentIDs)

	if err := h.svc.ValidateGrants(r.Context(), targetID, input.RoleIDs, input.Scopes, input.EnvironmentIDs, true); err != nil {
		if !h.writeGrantError(w, r, err) {
			h.app.Logger.Error("api_keys: principal grant validation error", "error", err, "targetUserId", targetID)
			response.InternalErrorCause(w, r, ErrAPIKeyCreateFailed, err)
		}
		return
	}

	result, err := h.svc.Create(r.Context(), targetID, &input)
	if err != nil {
		if !h.writeKeyError(w, r, err) {
			h.app.Logger.Error("api_keys: principal create error", "error", err, "targetUserId", targetID)
			response.InternalErrorCause(w, r, ErrAPIKeyCreateFailed, err)
		}
		return
	}

	// Never put result.Key here: the secret is shown once, in the response.
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.created_for_principal",
		Severity:   "warning",
		EntityType: "api_key",
		EntityID:   result.ID,
		EntityName: input.Name,
		Details:    "target_user_id=" + targetID + " target_username=" + result.Username,
	})

	response.Created(w, result)
}

// HandleListForPrincipal returns the keys a service principal owns, without secrets.
func (h *Handler) HandleListForPrincipal(w http.ResponseWriter, r *http.Request) {
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), targetID)
	if err != nil {
		h.app.Logger.Error("api_keys: principal list error", "error", err, "targetUserId", targetID)
		response.InternalErrorCause(w, r, ErrAPIKeyListFailed, err)
		return
	}
	FlagRotation(items, time.Now().UTC(), queryDays(r, "rotateAfterDays"), queryDays(r, "expiringWithinDays"))
	response.OK(w, items)
}

// HandleRevokeForPrincipal revokes an active key of a service principal, or deletes one
// that is already revoked. A key owned by anyone else is a 404 here, so this route
// cannot be used to reach another account's credentials.
func (h *Handler) HandleRevokeForPrincipal(w http.ResponseWriter, r *http.Request) {
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	keyID := chi.URLParam(r, "keyId")
	key, err := h.svc.Get(r.Context(), keyID)
	if err != nil {
		h.app.Logger.Error("api_keys: principal key lookup error", "error", err, "id", keyID)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if key == nil || key.UserID != targetID {
		response.NotFoundCode(w, r, ErrAPIKeyNotFound)
		return
	}
	h.retire(w, r, key, "target_user_id="+targetID)
}
