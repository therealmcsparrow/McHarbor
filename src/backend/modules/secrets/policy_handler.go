// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// approvalPort adapts the approvals contract to the port core/secrets asks for.
type approvalPort struct{ p approvalsc.Proposer }

// newApprovalPort returns nil when no Proposer is linked, so every two-person rule fails closed.
func newApprovalPort(p approvalsc.Proposer) coresecrets.ApprovalPort {
	if p == nil {
		return nil
	}
	return approvalPort{p: p}
}

func (a approvalPort) Propose(ctx context.Context, req coresecrets.ApprovalRequest) (coresecrets.ProposedApproval, error) {
	proposed, err := approvalsc.Propose(ctx, a.p, approvalsc.Proposal{
		Subject: approvalsc.Subject{Kind: req.Kind, ID: req.SubjectID, Name: req.SubjectName, EnvironmentID: req.EnvironmentID,
			Fingerprint: req.Fingerprint},
		RequesterID: req.RequesterID, RequesterName: req.RequesterName, Reason: req.Reason,
		RequiredApprovers: req.Approvers, ApproverPermission: req.ApproverPermission, ApproverPrincipals: req.ApproverPrincipals,
		Expires: req.Expires, RedeemWindow: req.RedeemWindow, Summary: req.Summary,
	})
	return coresecrets.ProposedApproval{ID: proposed.ID, ExpiresAt: proposed.ExpiresAt}, mapApprovalErr(err)
}

func (a approvalPort) Supersede(ctx context.Context, id string, actor coresecrets.Actor, s coresecrets.ApprovalSubject) error {
	return mapApprovalErr(approvalsc.Supersede(ctx, a.p, id, actor.ID, actor.Name,
		approvalsc.Subject{Kind: s.Kind, ID: s.ID, Fingerprint: s.Fingerprint}))
}

func (a approvalPort) Redeem(ctx context.Context, id, requesterID string, s coresecrets.ApprovalSubject) error {
	return mapApprovalErr(approvalsc.Redeem(ctx, a.p, id, requesterID, approvalsc.Subject{Kind: s.Kind, ID: s.ID, Fingerprint: s.Fingerprint}))
}

func (a approvalPort) Cancel(ctx context.Context, id, requesterID string, s coresecrets.ApprovalSubject) error {
	return mapApprovalErr(approvalsc.Cancel(ctx, a.p, id, requesterID, approvalsc.Subject{Kind: s.Kind, ID: s.ID, Fingerprint: s.Fingerprint}))
}

// mapApprovalErr turns the contract's refusals into the vault's, keeping the cause for the log.
func mapApprovalErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, approvalsc.ErrUnavailable):
		return fmt.Errorf("%w: %w", coresecrets.ErrPolicyApprovalsUnavailable, err)
	case errors.Is(err, approvalsc.ErrNotRedeemable), errors.Is(err, approvalsc.ErrNotFound), errors.Is(err, approvalsc.ErrNotRequester):
		return fmt.Errorf("%w: %w", coresecrets.ErrRevealApprovalInvalid, err)
	}
	return err
}

// respondPolicyError answers the policy's own refusals; it reports whether it wrote a response.
func respondPolicyError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, coresecrets.ErrPolicyInvalid):
		response.BadRequestCode(w, r, ErrSecretPolicyInvalid)
	case errors.Is(err, coresecrets.ErrRevealNever):
		response.ForbiddenCode(w, r, ErrSecretRevealNever)
	case errors.Is(err, coresecrets.ErrRevealApprovalRequired):
		// Not the approvals gate's "approval_required": nothing was held, the caller must ask first.
		response.ErrCodeWithData(w, r, http.StatusForbidden, ErrSecretRevealApprovalRequired, map[string]string{"reason": "reveal_request_required"})
	case errors.Is(err, coresecrets.ErrRevealApprovalInvalid):
		response.ConflictCode(w, r, ErrSecretRevealApprovalInvalid)
	case errors.Is(err, coresecrets.ErrPolicyApprovalsUnavailable):
		response.ServiceUnavailableCode(w, r, ErrSecretPolicyApprovalsUnavailable)
	case errors.Is(err, coresecrets.ErrPolicyNoApprover):
		response.ConflictCode(w, r, ErrSecretPolicyNoApprover)
	case errors.Is(err, coresecrets.ErrPolicyNotPending):
		response.ConflictCode(w, r, ErrSecretPolicyNotPending)
	case errors.Is(err, coresecrets.ErrPolicyChanged):
		response.ConflictCode(w, r, ErrSecretPolicyChanged)
	case errors.Is(err, coresecrets.ErrRevealRequestNotNeeded):
		response.ConflictCode(w, r, ErrSecretRevealRequestNotNeeded)
	default:
		return false
	}
	return true
}

func (h *Handler) respondPolicy(w http.ResponseWriter, r *http.Request, op string, err error) {
	if respondPolicyError(w, r, err) {
		return
	}
	h.respondServiceError(w, r, op, err, ErrSecretPolicyFailed)
}

// accepted writes a 202 success envelope: the change is held for a second person.
func accepted(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	if err := json.NewEncoder(w).Encode(response.APIResponse{Success: true, Version: response.EnvelopeVersion, Data: data}); err != nil {
		slog.Debug("secrets: writing a 202 failed", "error", err)
	}
}

func (h *Handler) auditPolicy(r *http.Request, action string, sec *coresecrets.Secret, details string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     action,
		Severity:   "warning",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    details,
	})
}

// HandleGetPolicy returns a secret's policy and any held loosening.
// GET /api/secrets/{id}/policy
func (h *Handler) HandleGetPolicy(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.loadSecret(w, r, "policy", coresecrets.ActionView, ErrSecretPolicyFailed)
	if !ok {
		return
	}
	policy, err := h.service.PolicyOf(r.Context(), sec.ID)
	if err != nil {
		h.respondPolicy(w, r, "policy", err)
		return
	}
	response.OK(w, policy)
}

// HandlePutPolicy sets a secret's policy: 200 when applied, 202 with an approval id when a
// loosening of a protected policy is held for a second person.
// PUT /api/secrets/{id}/policy
func (h *Handler) HandlePutPolicy(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var spec coresecrets.PolicySpec
	if err := response.DecodeBody(r, &spec); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	sec, ok := h.loadSecret(w, r, "policy", coresecrets.ActionView, ErrSecretPolicyFailed)
	if !ok {
		return
	}
	res, err := h.service.SetPolicy(r.Context(), h.approvals, coresecrets.Actor{ID: user.ID, Name: user.Username}, sec, spec)
	if err != nil {
		h.respondPolicy(w, r, "set policy", err)
		return
	}
	if !res.Applied {
		h.auditPolicy(r, "secret.policy_loosen_requested", sec, "approval="+res.ApprovalID+" to="+res.Policy.Pending.Label())
		accepted(w, res)
		return
	}
	h.auditPolicy(r, "secret.policy_changed", sec, res.Policy.Spec().Label())
	response.OK(w, res)
}

// HandleApplyPolicy applies a held loosening with the approval a second person gave it.
// POST /api/secrets/{id}/policy/apply
func (h *Handler) HandleApplyPolicy(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req coresecrets.PolicyApplyRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	sec, ok := h.loadSecret(w, r, "apply policy", coresecrets.ActionView, ErrSecretPolicyFailed)
	if !ok {
		return
	}
	policy, err := h.service.ApplyPendingPolicy(r.Context(), h.approvals, coresecrets.Actor{ID: user.ID, Name: user.Username}, sec, strings.TrimSpace(req.ApprovalID))
	if err != nil {
		h.respondPolicy(w, r, "apply policy", err)
		return
	}
	h.auditPolicy(r, "secret.policy_loosened", sec, "approval="+req.ApprovalID+" "+policy.Spec().Label())
	response.OK(w, policy)
}

// HandleCreateRevealRequest asks for a second person's approval to reveal a two-person secret.
// The caller needs reveal authority now (an elevation, or the solo path), as a reveal would.
// POST /api/secrets/{id}/reveal-requests
func (h *Handler) HandleCreateRevealRequest(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req coresecrets.RevealRequestBody
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) < revealReasonMinLength {
		response.BadRequestCode(w, r, ErrSecretRevealReason)
		return
	}
	sec, ok := h.loadSecret(w, r, "reveal request", coresecrets.ActionView, ErrSecretPolicyFailed)
	if !ok {
		return
	}
	path, ok := h.revealPath(w, r, sec)
	if !ok {
		return
	}
	if !h.permitted(w, r, sec, coresecrets.ActionReveal, ErrSecretPolicyFailed) {
		return
	}
	res, err := h.service.RequestReveal(r.Context(), h.approvals, coresecrets.Actor{ID: user.ID, Name: user.Username}, sec, reason)
	if err != nil {
		h.respondPolicy(w, r, "reveal request", err)
		return
	}
	h.auditPolicy(r, "secret.reveal_requested", sec, "approval="+res.ApprovalID+" path="+path+" reason="+reason)
	accepted(w, res)
}

// HandleCancelRevealRequest withdraws the caller's own reveal request.
// DELETE /api/secrets/{id}/reveal-requests/{approvalId}
func (h *Handler) HandleCancelRevealRequest(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	sec, ok := h.loadSecret(w, r, "cancel reveal request", coresecrets.ActionView, ErrSecretPolicyFailed)
	if !ok {
		return
	}
	if _, ok := h.revealPath(w, r, sec); !ok {
		return
	}
	approvalID := chi.URLParam(r, "approvalId")
	if err := h.service.CancelRevealRequest(r.Context(), h.approvals, user.ID, sec, approvalID); err != nil {
		h.respondPolicy(w, r, "cancel reveal request", err)
		return
	}
	h.auditPolicy(r, "secret.reveal_request_cancelled", sec, "approval="+approvalID)
	response.OK(w, coresecrets.RevealRequestResult{ApprovalID: approvalID})
}

// revealPolicy applies the secret's reveal mode after the reveal gate and the sudo check, spending
// a two-person approval. It returns the context to read with (it carries the redemption) and the
// audit suffix; on refusal it has written the response and the denial audit row.
func (h *Handler) revealPolicy(w http.ResponseWriter, r *http.Request, sec *coresecrets.Secret, userID, approvalID string) (context.Context, string, bool) {
	approvalID = strings.TrimSpace(approvalID)
	ctx, err := h.service.AuthorizeReveal(r.Context(), h.approvals, userID, sec, approvalID)
	if err != nil {
		reason := "policy"
		switch {
		case errors.Is(err, coresecrets.ErrRevealNever):
			reason = "policy_never"
		case errors.Is(err, coresecrets.ErrRevealApprovalRequired):
			reason = "approval_required"
		case errors.Is(err, coresecrets.ErrRevealApprovalInvalid):
			reason = "approval_invalid"
		case errors.Is(err, coresecrets.ErrPolicyApprovalsUnavailable):
			reason = "approvals_unavailable"
		}
		h.auditPolicy(r, "reveal_secret_denied", sec, "reason="+reason)
		h.respondPolicy(w, r, "reveal policy", err)
		return r.Context(), "", false
	}
	suffix := ""
	if approvalID != "" && ctx != r.Context() {
		suffix = " approval=" + approvalID
	}
	return ctx, suffix, true
}
