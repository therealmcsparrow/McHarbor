// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxExchangeBody bounds the unauthenticated exchange body; a CI token is a few kilobytes.
const maxExchangeBody = 64 << 10

// HandleListPolicies returns every trust policy. A policy holds no secret: its issuer, rules
// and grant are configuration, and the minted keys are listed with the other keys.
func (h *Handler) HandleListPolicies(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListPolicies(r.Context())
	if err != nil {
		h.app.Logger.Error("api_keys: list trust policies", "error", err)
		response.InternalErrorCause(w, r, ErrWorkloadListFailedCode, err)
		return
	}
	response.OK(w, items)
}

// PolicyOptions is what the trust policy form needs: the grant options of the caller and the
// audience a policy gets when none is typed.
type PolicyOptions struct {
	GrantOptions
	DefaultAudience string `json:"defaultAudience"`
}

// HandlePolicyOptions returns the roles, environments and permissions the caller may put on a
// policy, computed exactly as for a key the caller mints, and the default audience.
func (h *Handler) HandlePolicyOptions(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	options, err := h.svc.GrantOptions(r.Context(), user.ID)
	if err != nil {
		h.app.Logger.Error("api_keys: policy options error", "error", err, "userId", user.ID)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	response.OK(w, PolicyOptions{GrantOptions: *options, DefaultAudience: defaultAudience(r)})
}

// defaultAudience is this instance's address as the admin reaches it, scheme and host only. An
// audience naming the instance means a CI token requested for another McHarbor is refused here;
// the CLI requests the same value, read from MCHARBOR_URL.
func defaultAudience(r *http.Request) string {
	return httpx.BaseURL(r)
}

// requirePolicySession refuses a policy change made with an API key, and one made from a session
// without a live step-up window: a trust policy decides which CI tokens become credentials, so
// neither a leaked key nor a stolen cookie alone may change one. It answers the refusal itself.
func (h *Handler) requirePolicySession(w http.ResponseWriter, r *http.Request) bool {
	return h.requireStepUp(w, r, auth.SudoScopeWorkloadPolicy, ErrWorkloadNeedsSessionCode)
}

// requireStepUp refuses an API key with sessionCode, and a session without a live step-up window
// for scope. It answers the refusal itself and reports whether the request may go on.
func (h *Handler) requireStepUp(w http.ResponseWriter, r *http.Request, scope string, sessionCode i18n.MsgCode) bool {
	if rbac.APIKeyFromContext(r.Context()) != nil {
		response.ForbiddenCode(w, r, sessionCode)
		return false
	}
	if h.app.AuthService == nil {
		return true
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return false
	}
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, scope)
	if err != nil {
		h.app.Logger.Error("api_keys: checking step-up window failed", "error", err)
	}
	if err != nil || !ok {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return false
	}
	return true
}

// HandleCreatePolicy stores a trust policy and its service principal.
func (h *Handler) HandleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if !h.requirePolicySession(w, r) {
		return
	}
	in, ok := h.decodePolicy(w, r, user.ID)
	if !ok {
		return
	}
	policy, err := h.svc.CreatePolicy(r.Context(), user.ID, in)
	if err != nil {
		h.writePolicyFailure(w, r, err, "create")
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.workload_policy_created",
		Severity:   "warning",
		EntityType: "api_key_trust_policy",
		EntityID:   policy.ID,
		EntityName: policy.Name,
		Details:    policyAuditDetails(policy),
	})
	response.Created(w, policy)
}

// HandleUpdatePolicy replaces a trust policy; every live key it minted is revoked.
func (h *Handler) HandleUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if !h.requirePolicySession(w, r) {
		return
	}
	id := chi.URLParam(r, "policyId")
	before, err := h.svc.Policy(r.Context(), id)
	if err != nil {
		h.writePolicyFailure(w, r, err, "read")
		return
	}
	in, ok := h.decodePolicy(w, r, user.ID)
	if !ok {
		return
	}
	policy, err := h.svc.UpdatePolicy(r.Context(), id, user.ID, in)
	if err != nil {
		h.writePolicyFailure(w, r, err, "update")
		return
	}
	h.jwks.Forget(before.Issuer)
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.workload_policy_updated",
		Severity:   "warning",
		EntityType: "api_key_trust_policy",
		EntityID:   policy.ID,
		EntityName: policy.Name,
		Details:    policyAuditDetails(policy) + " live_keys_revoked=true",
	})
	response.OK(w, policy)
}

// HandleDeletePolicy removes a trust policy, revokes its keys and disables its principal.
func (h *Handler) HandleDeletePolicy(w http.ResponseWriter, r *http.Request) {
	if !h.requirePolicySession(w, r) {
		return
	}
	policy, err := h.svc.DeletePolicy(r.Context(), chi.URLParam(r, "policyId"))
	if err != nil {
		h.writePolicyFailure(w, r, err, "delete")
		return
	}
	h.jwks.Forget(policy.Issuer)
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "api_key.workload_policy_deleted",
		Severity:   "warning",
		EntityType: "api_key_trust_policy",
		EntityID:   policy.ID,
		EntityName: policy.Name,
		Details:    "issuer=" + clip(policy.Issuer) + " principal=" + policy.PrincipalID,
	})
	response.OKMsg(w, r, MsgWorkloadPolicyDeletedCode)
}

// decodePolicy reads, normalizes and grant-checks a policy body, answering any refusal itself.
func (h *Handler) decodePolicy(w http.ResponseWriter, r *http.Request, callerID string) (*TrustPolicyInput, bool) {
	var in TrustPolicyInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return nil, false
	}
	if strings.TrimSpace(in.Audience) == "" {
		in.Audience = defaultAudience(r)
	}
	if err := NormalizePolicyInput(&in); err != nil {
		h.writePolicyFailure(w, r, err, "validate")
		return nil, false
	}
	if err := h.svc.ValidatePolicyGrants(r.Context(), callerID, &in); err != nil {
		h.writePolicyFailure(w, r, err, "validate grants")
		return nil, false
	}
	return &in, true
}

// writePolicyFailure maps a policy error to its response; anything unrecognised is a logged 500.
func (h *Handler) writePolicyFailure(w http.ResponseWriter, r *http.Request, err error, op string) {
	codes := []struct {
		err  error
		code i18n.MsgCode
	}{
		{ErrWorkloadNameRequired, ErrWorkloadNameCode},
		{ErrWorkloadIssuerInvalid, ErrWorkloadIssuerCode},
		{ErrWorkloadPresetInvalid, ErrWorkloadPresetCode},
		{ErrWorkloadAudienceInvalid, ErrWorkloadAudienceCode},
		{ErrWorkloadRulesInvalid, ErrWorkloadRulesCode},
		{ErrWorkloadRulesUnbound, ErrWorkloadRulesUnboundCode},
		{ErrWorkloadRolesRequired, ErrWorkloadRolesCode},
		{ErrWorkloadScopeOutsideRole, ErrWorkloadScopeCode},
		{ErrWorkloadTTLInvalid, ErrWorkloadTTLInvalidCode},
		{ErrWorkloadMaxAgeInvalid, ErrWorkloadMaxAgeCode},
	}
	for _, c := range codes {
		if errors.Is(err, c.err) {
			response.BadRequestCode(w, r, c.code)
			return
		}
	}
	switch {
	case h.writeGrantError(w, r, err):
	case errors.Is(err, ErrWorkloadNameTaken):
		response.ConflictCode(w, r, ErrWorkloadNameTakenCode)
	case errors.Is(err, ErrWorkloadPolicyNotFound):
		response.NotFoundCode(w, r, ErrWorkloadNotFoundCode)
	default:
		h.app.Logger.Error("api_keys: trust policy "+op+" failed", "error", err)
		code := ErrWorkloadSaveFailedCode
		if op == "delete" {
			code = ErrWorkloadDeleteFailedCode
		}
		response.InternalErrorCause(w, r, code, err)
	}
}

// policyAuditDetails names what a policy trusts and grants, for the audit row.
func policyAuditDetails(p *TrustPolicy) string {
	details := "issuer=" + clip(p.Issuer) + " audience=" + clip(p.Audience) +
		" ttl_minutes=" + strconv.Itoa(p.TTLMinutes) + " enabled=" + strconv.FormatBool(p.Enabled) + " principal=" + p.PrincipalID
	for _, rule := range p.ClaimRules {
		details += " rule:" + clip(rule.Claim) + "=" + clip(rule.Pattern)
	}
	return details
}

// HandleWorkloadExchange trades a CI system's OIDC token for a short-lived API key. It runs
// before authentication: the token is the credential. The audit row records the policy and a
// claim summary; neither the token nor the minted key is logged anywhere.
func (h *Handler) HandleWorkloadExchange(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxExchangeBody)
	var in WorkloadExchangeInput
	if err := response.DecodeBody(r, &in); err != nil || in.Token == "" {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	outcome, err := h.svc.WorkloadExchange(r.Context(), h.jwks, &in, time.Now().UTC())
	if err != nil {
		h.writeExchangeRefusal(w, r, err)
		return
	}
	res := outcome.Result
	expiresAt := ""
	if res.ExpiresAt != nil {
		expiresAt = *res.ExpiresAt
	}
	h.app.AuditLog.LogWithUser(r, outcome.Policy.PrincipalID, outcome.Policy.PrincipalUsername, audit.Entry{
		Action:     "apikey.workload_exchange",
		EntityType: "api_key",
		EntityID:   res.ID,
		EntityName: res.Name,
		Details:    outcome.ClaimSummary + " expires_at=" + expiresAt,
	})
	response.Created(w, res)
}

// writeExchangeRefusal answers a failed exchange. Refusals are 4xx with a code that tells a CI
// operator what to fix; the log line carries the precise reason, never the token.
func (h *Handler) writeExchangeRefusal(w http.ResponseWriter, r *http.Request, err error) {
	// A verified token that no policy accepts is a CI pipeline knocking on the wrong door, or a
	// probe with a real token; either way the operator should see it, without the token.
	var refusal *WorkloadRefusal
	if errors.As(err, &refusal) {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "apikey.workload_exchange_refused",
			Severity:   "warning",
			EntityType: "api_key_trust_policy",
			Details:    refusal.ClaimSummary + " reason=" + logReason(refusal.Err),
		})
	}
	refusals := []struct {
		err    error
		status int
		code   i18n.MsgCode
	}{
		{ErrWorkloadTokenInvalid, http.StatusUnauthorized, ErrWorkloadTokenInvalidCode},
		{ErrWorkloadTokenExpired, http.StatusUnauthorized, ErrWorkloadTokenExpiredCode},
		{ErrWorkloadReplay, http.StatusUnauthorized, ErrWorkloadReplayCode},
		{ErrWorkloadNoPolicy, http.StatusForbidden, ErrWorkloadNoPolicyCode},
		{ErrWorkloadAmbiguous, http.StatusConflict, ErrWorkloadAmbiguousCode},
		{ErrWorkloadTTL, http.StatusBadRequest, ErrWorkloadTTLCode},
		{ErrWorkloadTooMany, http.StatusTooManyRequests, ErrWorkloadTooManyCode},
		{ErrWorkloadKeysUnreadable, http.StatusServiceUnavailable, ErrWorkloadKeysUnavailableCode},
	}
	for _, ref := range refusals {
		if errors.Is(err, ref.err) {
			h.app.Logger.Warn("api_keys: workload exchange refused", "reason", logReason(err), "status", ref.status)
			response.ErrCode(w, r, ref.status, ref.code)
			return
		}
	}
	h.app.Logger.Error("api_keys: workload exchange failed", "error", err)
	response.InternalErrorCause(w, r, ErrWorkloadExchangeFailedCode, err)
}

// maxLogReason caps a refusal reason in the log: a reason can quote an attacker-chosen header
// value such as the algorithm name, and an unauthenticated caller must not be able to bloat logs.
const maxLogReason = 300

// logReason is err as text, control characters replaced and cut to maxLogReason runes.
func logReason(err error) string {
	text := []rune(fmt.Sprint(err))
	if len(text) > maxLogReason {
		text = text[:maxLogReason]
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, string(text))
}
