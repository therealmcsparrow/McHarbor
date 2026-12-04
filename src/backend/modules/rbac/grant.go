// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// ReasonGrantNotHeld is the refusal reason the editor reads to name the missing key.
const ReasonGrantNotHeld = "grant_not_held"

// PolicyGrantRefusal is the data of a 403 ErrRBACPolicyGrantNotHeld: the first key the
// author does not hold, so the editor can say which one.
type PolicyGrantRefusal struct {
	Reason     string `json:"reason"`
	Permission string `json:"permission"`
}

// ruleOfInput is the deciding part of an editor submission.
func ruleOfInput(in PolicyInput) *rbac.PolicyRule {
	return &rbac.PolicyRule{Effect: in.Effect, ResourceType: in.ResourceType, Expression: in.Expression,
		Priority: in.Priority, Enabled: in.Enabled, Permissions: in.Permissions}
}

// refuseUnheldGrant applies rbac.AssessPolicyChange, the rule config-as-code applies to an
// imported policy: the author must hold, globally, every key the change grants or guards.
// It answers the request itself (403 naming the key, or 500) and reports whether it did.
func (h *Handler) refuseUnheldGrant(w http.ResponseWriter, r *http.Request, action string, before, after *rbac.PolicyRule) bool {
	_, keys := rbac.AssessPolicyChange(action, before, after)
	missing, err := rbac.FirstUnheldPolicyKey(r.Context(), keys, func(_ context.Context, p rbac.Permission) (bool, error) {
		return h.app.RBACService.AllowedOn(r, "", p)
	})
	if err != nil {
		h.app.Logger.Error("rbac: checking the keys a policy change grants", "action", action, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return true
	}
	if missing == "" {
		return false
	}
	h.app.RBACService.RecordDenied(r, auth.UserFromContext(r.Context()), missing, "")
	response.ErrCodeWithData(w, r, http.StatusForbidden, ErrRBACPolicyGrantNotHeld,
		PolicyGrantRefusal{Reason: ReasonGrantNotHeld, Permission: string(missing)})
	return true
}
