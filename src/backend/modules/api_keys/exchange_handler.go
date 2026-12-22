// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// HandleExchange mints a short-lived child of the API key the request authenticated with.
// A cookie session has no key to exchange and is refused. The child's secret is returned once.
func (h *Handler) HandleExchange(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	principal := rbac.APIKeyFromContext(r.Context())
	if principal == nil {
		response.ForbiddenCode(w, r, ErrAPIKeyExchangeNeedsKey)
		return
	}
	// A key a trust policy minted is a child of a CI token, not of a key; it never exchanges.
	if workload, err := h.svc.IsWorkloadKeyID(r.Context(), principal.KeyID); err != nil {
		h.app.Logger.Error("api_keys: workload key lookup failed", "error", err, "keyId", principal.KeyID)
		response.InternalErrorCause(w, r, ErrAPIKeyExchangeFailed, err)
		return
	} else if workload {
		response.ForbiddenCode(w, r, ErrAPIKeyExchangeNotAllowed)
		return
	}

	// Nor does any other key of a service principal: a child is not vouched for, so it could never
	// authenticate.
	if kind, _, err := h.svc.PrincipalKind(r.Context(), user.ID); err != nil {
		h.app.Logger.Error("api_keys: exchange owner lookup failed", "error", err, "keyId", principal.KeyID)
		response.InternalErrorCause(w, r, ErrAPIKeyExchangeFailed, err)
		return
	} else if kind == rbac.PrincipalKindService {
		response.ForbiddenCode(w, r, ErrAPIKeyExchangeNotAllowed)
		return
	}

	var input ExchangeAPIKeyInput
	if err := response.DecodeBody(r, &input); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	result, err := h.svc.Exchange(r.Context(), principal.KeyID, &input, time.Now().UTC())
	if err != nil {
		if !h.writeKeyError(w, r, err) {
			h.app.Logger.Error("api_keys: exchange error", "error", err, "parentId", principal.KeyID)
			response.InternalErrorCause(w, r, ErrAPIKeyExchangeFailed, err)
		}
		return
	}

	requested := input.TTLMinutes
	if requested == 0 {
		requested = DefaultExchangeTTLMinutes
	}
	expiresAt := ""
	if result.ExpiresAt != nil {
		expiresAt = *result.ExpiresAt
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "exchange",
		EntityType: "api_key",
		EntityID:   result.ID,
		EntityName: result.Name,
		Details: "parent=" + principal.KeyID + " ttl_minutes=" + strconv.Itoa(effectiveTTLMinutes(result.CreatedAt, expiresAt, requested)) +
			" requested_ttl_minutes=" + strconv.Itoa(requested) + " expires_at=" + expiresAt,
	})
	response.Created(w, result)
}

// effectiveTTLMinutes is the lifetime actually granted, which the parent's expiry may have
// shortened; it falls back to the requested one when either stamp does not parse.
func effectiveTTLMinutes(createdAt, expiresAt string, requested int) int {
	created, err1 := time.Parse(time.RFC3339, createdAt)
	expires, err2 := time.Parse(time.RFC3339, expiresAt)
	if err1 != nil || err2 != nil {
		return requested
	}
	return int(math.Round(expires.Sub(created).Minutes()))
}

// writeKeyError maps the grant, allow-list and exchange sentinels to their responses. It
// returns false when err is none of them, leaving the caller to answer 500.
func (h *Handler) writeKeyError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case h.writeGrantError(w, r, err):
	case errors.Is(err, ErrCIDRInvalid):
		response.BadRequestCode(w, r, ErrAPIKeyCIDRInvalid)
	case errors.Is(err, ErrCIDRTooMany):
		response.BadRequestCode(w, r, ErrAPIKeyCIDRTooMany)
	case errors.Is(err, ErrExchangeTTL):
		response.BadRequestCode(w, r, ErrAPIKeyExchangeTTL)
	case errors.Is(err, ErrExchangeExceedsParent):
		response.BadRequestCode(w, r, ErrAPIKeyExchangeExceedsParent)
	case errors.Is(err, ErrExchangeNotAllowed):
		response.ForbiddenCode(w, r, ErrAPIKeyExchangeNotAllowed)
	case errors.Is(err, ErrEphemeralImmutable):
		response.ConflictCode(w, r, ErrAPIKeyEphemeralImmutable)
	case errors.Is(err, ErrExchangeTooMany):
		response.ErrCode(w, r, http.StatusTooManyRequests, ErrAPIKeyExchangeTooMany)
	case errors.Is(err, ErrSigningUnavailable):
		response.ErrCode(w, r, http.StatusServiceUnavailable, ErrAPIKeySigningUnavailable)
	case errors.Is(err, auth.ErrSudoRequired):
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
	case errors.Is(err, ErrSigningNeedsSession):
		response.ForbiddenCode(w, r, ErrAPIKeySigningNeedsSession)
	case errors.Is(err, ErrSigningNeedsSignedCaller):
		response.ForbiddenCode(w, r, ErrAPIKeySigningNeedsSignedCaller)
	case errors.Is(err, ErrSigningStateChanged):
		response.ConflictCode(w, r, ErrAPIKeySigningStateChanged)
	default:
		return false
	}
	return true
}
