// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"errors"
	"net/http"
	"strconv"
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

// HandleCreateForPrincipal mints an on-behalf approval key for a flagged service principal and
// returns it once. For any other principal it refuses with 410: the Bearer check admits a service
// principal's key only when its module vouches for it (a trust policy's key, or an on-behalf key),
// so a key made here for an unflagged principal could never authenticate.
func (h *Handler) HandleCreateForPrincipal(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	status, err := h.svc.OnBehalfStatusOf(r.Context(), targetID)
	if err != nil {
		h.app.Logger.Error("api_keys: on-behalf flag lookup failed", "error", err, "targetUserId", targetID)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if !status.Enabled || !status.Eligible {
		response.ErrCode(w, r, http.StatusGone, ErrAPIKeyPrincipalKeysRetired)
		return
	}
	if !h.requireOnBehalfStepUp(w, r, targetID, "create") {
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
	input.Scopes = dedupe(input.Scopes)
	input.EnvironmentIDs = nonNil(input.EnvironmentIDs)
	if err := ValidateOnBehalfGrants(&input); err != nil {
		response.BadRequestCode(w, r, ErrOnBehalfGrantCode)
		return
	}
	// The principal must hold each scope itself: a key is the intersection with its owner.
	if err := h.svc.ValidateGrants(r.Context(), targetID, input.RoleIDs, input.Scopes, input.EnvironmentIDs, true); err != nil {
		if !h.writeGrantError(w, r, err) {
			h.app.Logger.Error("api_keys: on-behalf grant validation error", "error", err, "targetUserId", targetID)
			response.InternalErrorCause(w, r, ErrAPIKeyCreateFailed, err)
		}
		return
	}
	result, err := h.svc.CreateOnBehalf(r.Context(), targetID, user.ID, &input)
	if errors.Is(err, ErrOnBehalfNotFlagged) {
		response.ErrCode(w, r, http.StatusGone, ErrAPIKeyPrincipalKeysRetired)
		return
	}
	if err != nil {
		if !h.writeKeyError(w, r, err) {
			h.app.Logger.Error("api_keys: on-behalf key create error", "error", err, "targetUserId", targetID)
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
		Details: "target_user_id=" + targetID + " target_username=" + result.Username + " on_behalf=true scopes=" + strings.Join(input.Scopes, ",") +
			" environments=" + strings.Join(result.EnvironmentIDs, ",") + " allowed_cidrs=" + strings.Join(result.AllowedCIDRs, ",") +
			" expires_at=" + deref(result.ExpiresAt),
	})
	response.Created(w, result)
}

// requireOnBehalfStepUp is requireStepUp for the on-behalf routes, auditing a refusal: someone
// trying to hand out an approval vote without a fresh sign-in is worth a reviewer's look.
func (h *Handler) requireOnBehalfStepUp(w http.ResponseWriter, r *http.Request, targetID, op string) bool {
	if h.requireStepUp(w, r, auth.SudoScopeOnBehalfKeys, ErrOnBehalfSessionCode) {
		return true
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.on_behalf_refused",
		Severity:   "warning",
		EntityType: "user",
		EntityID:   targetID,
		Details:    "operation=" + op + " reason=step_up_required target_user_id=" + targetID,
	})
	return false
}

// deref is the string p points at, or empty for nil.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// HandleOnBehalfStatus reports whether a service principal may hold on-behalf approval keys.
func (h *Handler) HandleOnBehalfStatus(w http.ResponseWriter, r *http.Request) {
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	status, err := h.svc.OnBehalfStatusOf(r.Context(), targetID)
	if err != nil {
		h.app.Logger.Error("api_keys: on-behalf flag lookup failed", "error", err, "targetUserId", targetID)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	response.OK(w, status)
}

// HandleEnableOnBehalf flags a service principal for on-behalf approval keys. It needs a session
// with a step-up window and is audited at warning; a workload principal is refused.
func (h *Handler) HandleEnableOnBehalf(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	if !h.requireOnBehalfStepUp(w, r, targetID, "allow") {
		return
	}
	changed, err := h.svc.EnableOnBehalf(r.Context(), targetID, user.ID)
	if errors.Is(err, ErrOnBehalfWorkloadPrincipal) {
		response.BadRequestCode(w, r, ErrOnBehalfWorkloadCode)
		return
	}
	if err != nil {
		h.app.Logger.Error("api_keys: enabling on-behalf keys failed", "error", err, "targetUserId", targetID)
		response.InternalErrorCause(w, r, ErrOnBehalfSaveFailedCode, err)
		return
	}
	if changed {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "api_key.on_behalf_enabled",
			Severity:   "warning",
			EntityType: "user",
			EntityID:   targetID,
			Details:    "target_user_id=" + targetID + " scopes=approvals.view,approvals.decide",
		})
	}
	h.HandleOnBehalfStatus(w, r)
}

// HandleDisableOnBehalf clears the flag; every non-workload key of the principal stops at once and
// is revoked. Same session, step-up and audit rules as enabling.
func (h *Handler) HandleDisableOnBehalf(w http.ResponseWriter, r *http.Request) {
	if auth.UserFromContext(r.Context()) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	targetID, ok := h.principalTarget(w, r)
	if !ok {
		return
	}
	if !h.requireOnBehalfStepUp(w, r, targetID, "stop") {
		return
	}
	revoked, err := h.svc.DisableOnBehalf(r.Context(), targetID)
	if err != nil {
		h.app.Logger.Error("api_keys: disabling on-behalf keys failed", "error", err, "targetUserId", targetID)
		response.InternalErrorCause(w, r, ErrOnBehalfSaveFailedCode, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.on_behalf_disabled",
		Severity:   "warning",
		EntityType: "user",
		EntityID:   targetID,
		Details:    "target_user_id=" + targetID + " keys_revoked=" + strconv.Itoa(len(revoked)),
	})
	h.HandleOnBehalfStatus(w, r)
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
