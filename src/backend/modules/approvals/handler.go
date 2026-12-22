// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/pushmsg"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler is the HTTP layer for approval rules and requests.
type Handler struct {
	app     *router.AppDeps
	svc     *Service
	sources *Sources
	// push reaches approvers away from a desk; nil sends nothing.
	push pushc.Notifier
	// issuers names who issued a service principal's key; nil refuses every keyed on-behalf vote.
	issuers apikeysc.VouchedKeyIssuers
	// sudo reports the caller's live secrets step-up window; nil reads the session cookie. A test seam.
	sudo func(r *http.Request) (bool, error)
	// stepUpSudo reports the caller's live step-up window for a scope; nil reads the session cookie. A test seam.
	stepUpSudo func(r *http.Request, scope string) (bool, error)
}

// NewHandler builds the handler; the stored bodies are encrypted with the
// application key, so a database dump alone never yields a held payload.
func NewHandler(app *router.AppDeps) *Handler {
	var enc Encrypter
	if app.Encryption != nil {
		enc = app.Encryption
	}
	svc := NewService(app.DB, enc)
	if app.RBACService != nil {
		svc.WithRoles(app.RBACService.RoleIDs)
	}
	var routes PluginRouteServer
	if app.PluginRoutes != nil {
		routes = app.PluginRoutes
	}
	return &Handler{app: app, svc: svc, sources: NewSources(svc, routes, plugincaps.Default.ApprovalSources, app.Logger)}
}

type reasonData struct {
	Reason string `json:"reason"`
}

// writeError maps service errors onto existing codes with a machine reason, so no
// new message code (and no plugin rebuild) is needed.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFoundCode(w, r, i18n.ErrNotFound)
	case errors.Is(err, ErrUnknownPluginPermission):
		response.BadRequestCodeWithData(w, r, i18n.ErrInvalidBody, reasonData{Reason: "unknown_plugin_permission"})
	case errors.Is(err, ErrInvalidRule):
		response.BadRequestCodeWithData(w, r, i18n.ErrInvalidBody, reasonData{Reason: "invalid_rule"})
	case errors.Is(err, ErrExpired):
		response.ErrCodeWithData(w, r, http.StatusConflict, ErrGitOpsApprovalExpired, reasonData{Reason: "expired"})
	case errors.Is(err, ErrSelfApproval):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrForbidden, reasonData{Reason: "separation_of_duties"})
	case errors.Is(err, ErrApproverLacksPerm):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrRBACPermissionDenied, reasonData{Reason: "approver_permission"})
	case errors.Is(err, ErrOnBehalfIssuer):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrForbidden, reasonData{Reason: "on_behalf_key_issuer"})
	case errors.Is(err, ErrOnBehalfServiceOnly):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrForbidden, reasonData{Reason: "on_behalf_service_only"})
	case errors.Is(err, ErrOnBehalfUnknownUser), errors.Is(err, ErrOnBehalfNotPerson), errors.Is(err, ErrOnBehalfUnavailable):
		// One answer for every reason, so a caller cannot probe which usernames exist; the audit row keeps the reason.
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrForbidden, reasonData{Reason: "on_behalf_rejected"})
	case errors.Is(err, ErrNotRequester):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrForbidden, reasonData{Reason: "not_requester"})
	case errors.Is(err, ErrAccountVoteLimit):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "service_account_vote_limit"})
	case errors.Is(err, ErrAlreadyDecided):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "already_decided"})
	case errors.Is(err, ErrNotPending):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "not_pending"})
	case errors.Is(err, ErrNotApproved):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "not_approved"})
	case errors.Is(err, ErrPluginSourced):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "plugin_sourced"})
	case errors.Is(err, ErrAlreadyExecuted):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "already_executed"})
	case errors.Is(err, ErrSubjectRedeemOnly):
		response.ErrCodeWithData(w, r, http.StatusConflict, i18n.ErrForbidden, reasonData{Reason: "subject_redeem_only"})
	case errors.Is(err, ErrApproverNotListed):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrRBACPermissionDenied, reasonData{Reason: "approver_not_listed"})
	case errors.Is(err, ErrSubjectSudoRequired):
		response.ErrCodeWithData(w, r, http.StatusForbidden, i18n.ErrSudoRequired, reasonData{Reason: "step_up_required"})
	default:
		h.app.Logger.Error("approvals: "+op, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
	}
}

// HandleCategories lists the risk categories a rule can name.
func (h *Handler) HandleCategories(w http.ResponseWriter, r *http.Request) {
	response.OK(w, Categories())
}

// HandleListRules returns every rule.
func (h *Handler) HandleListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.svc.ListRules(r.Context())
	if err != nil {
		h.writeError(w, r, "list rules", err)
		return
	}
	response.OK(w, rules)
}

// HandleCreateRule stores a new rule.
func (h *Handler) HandleCreateRule(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in RuleInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	rule, err := h.svc.CreateRule(r.Context(), in, user.ID)
	if err != nil {
		h.writeError(w, r, "create rule", err)
		return
	}
	h.auditRule(r, "approval_rule.create", rule)
	response.Created(w, rule)
}

// HandleUpdateRule replaces a rule.
func (h *Handler) HandleUpdateRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	rule, err := h.svc.UpdateRule(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		h.writeError(w, r, "update rule", err)
		return
	}
	h.auditRule(r, "approval_rule.update", rule)
	response.OK(w, rule)
}

// HandleDeleteRule removes a rule.
func (h *Handler) HandleDeleteRule(w http.ResponseWriter, r *http.Request) {
	rule, err := h.svc.DeleteRule(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, r, "delete rule", err)
		return
	}
	h.auditRule(r, "approval_rule.delete", rule)
	response.NoContent(w)
}

func (h *Handler) auditRule(r *http.Request, action string, rule *Rule) {
	env := ""
	if rule.EnvironmentID != nil {
		env = *rule.EnvironmentID
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        action,
		EntityType:    "approval_rule",
		EntityID:      rule.ID,
		EntityName:    rule.Category,
		Details:       fmt.Sprintf("enabled=%t required=%d approver=%s expiry_minutes=%d one_vote_per_service_account=%t", rule.Enabled, rule.RequiredApprovers, rule.ApproverPermission, rule.ExpiryMinutes, rule.OneVotePerServiceAccount),
		EnvironmentID: env,
	})
}

// HandleList returns every request, for approvers and auditors.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	h.syncSources(r)
	page, perPage := response.ParsePagination(r)
	items, total, err := h.svc.List(r.Context(), r.URL.Query().Get("status"), "", page, perPage, keyFence(r)...)
	if err != nil {
		h.writeError(w, r, "list", err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// HandleListMine returns the caller's own requests.
func (h *Handler) HandleListMine(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	page, perPage := response.ParsePagination(r)
	items, total, err := h.svc.List(r.Context(), r.URL.Query().Get("status"), user.ID, page, perPage, keyFence(r)...)
	if err != nil {
		h.writeError(w, r, "list mine", err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// HandleGet returns one request to its requester or to anyone who may read the queue.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	req, err := h.svc.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, r, "get", err)
		return
	}
	if !insideFence(req, keyFence(r)) {
		response.NotFoundCode(w, r, i18n.ErrNotFound)
		return
	}
	if req.RequesterID != user.ID && user.ID != "system" {
		ok, err := h.holdsAny(r.Context(), user.ID, "", PermApprovalsView, PermApprovalsDecide)
		if err != nil {
			h.writeError(w, r, "get permission", err)
			return
		}
		if !ok {
			response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
			return
		}
	}
	response.OK(w, req)
}

func (h *Handler) holdsAny(ctx context.Context, userID, env string, perms ...rbac.Permission) (bool, error) {
	for _, p := range perms {
		ok, err := h.app.RBACService.HasPermissionUnlessDenied(ctx, userID, env, p)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// HandleDecide records an approve or deny from someone other than the requester.
func (h *Handler) HandleDecide(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in DecideInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	approver := decider{id: user.ID, name: user.Username}
	var via *Via
	if in.OnBehalfOf != "" {
		person, err := h.resolveOnBehalf(r, user, in.OnBehalfOf)
		if err != nil {
			h.writeError(w, r, "decide on behalf", err)
			return
		}
		approver = decider{id: person.ID, name: person.Username, onBehalf: true}
		issuers, err := h.keyIssuers(r)
		if err != nil {
			h.writeError(w, r, "decide key issuers", err)
			return
		}
		via = &Via{ID: user.ID, Name: user.Username, Issuers: issuers}
	}
	if err := h.checkSubjectDecision(r, chi.URLParam(r, "id"), via != nil); err != nil {
		h.writeError(w, r, "decide step-up", err)
		return
	}
	if err := h.checkStepUpDecisionByID(r, chi.URLParam(r, "id"), via != nil, in.Approve); err != nil {
		h.writeError(w, r, "decide step-up park", err)
		return
	}
	can := func(ctx context.Context, perm, env string) (bool, error) {
		if !approver.onBehalf && approver.id == "system" {
			return true, nil
		}
		if approver.onBehalf {
			// The route gates a caller on approvals.decide, so the named user must hold it too, or a
			// user who may not decide at all could be given a vote through the principal.
			if ok, err := h.app.RBACService.HasPermissionUnlessDenied(ctx, approver.id, "", PermApprovalsDecide); err != nil || !ok {
				return false, err
			}
			// The principal carries the vote, so its own rights bound it as well (key, principal and named user).
			if ok, err := h.app.RBACService.HasPermissionUnlessDenied(ctx, via.ID, env, rbac.Permission(perm)); err != nil || !ok {
				return false, err
			}
		}
		return h.app.RBACService.HasPermissionUnlessDenied(ctx, approver.id, env, rbac.Permission(perm))
	}
	req, err := h.svc.DecideVia(r.Context(), chi.URLParam(r, "id"), approver.id, approver.name, via, in, can)
	if err != nil {
		if via != nil {
			h.auditOnBehalfDecisionRefused(r, err, approver.name, via.Name)
		}
		h.writeError(w, r, "decide", err)
		return
	}
	action := "approval.deny"
	severity := "warning"
	if in.Approve {
		action = "approval.approve"
		severity = "success"
	}
	extra := fmt.Sprintf("note=%q", in.Note)
	if via != nil {
		// The identities come first and the note is quoted last, so free text cannot pose as a field.
		extra = fmt.Sprintf("decided_by=%s via=%s %s", approver.name, via.Name, extra)
	}
	h.auditRequest(r, action, severity, req, extra)
	if req.SourcePlugin != "" {
		h.sources.Deliver(r.Context(), user)
		if fresh, err := h.svc.Get(r.Context(), req.ID); err == nil {
			req = fresh
		}
	}
	response.OK(w, req)
}

// decider is who a decision counts as: the caller, or the person a service principal named.
type decider struct {
	id, name string
	onBehalf bool
}

// resolveOnBehalf admits onBehalfOf only from a service principal and resolves the named person.
// Every refusal is audited, because a person trying to vote as someone else is worth a reviewer's look.
func (h *Handler) resolveOnBehalf(r *http.Request, caller *auth.User, username string) (*Person, error) {
	service, err := h.app.RBACService.IsServicePrincipal(r.Context(), caller.ID)
	if err != nil {
		return nil, err
	}
	if !service {
		h.auditOnBehalfRefused(r, "on_behalf_service_only", username)
		return nil, ErrOnBehalfServiceOnly
	}
	person, err := h.svc.ResolvePerson(r.Context(), username)
	if err != nil {
		switch {
		case errors.Is(err, ErrOnBehalfUnknownUser):
			h.auditOnBehalfRefused(r, "unknown_user", username)
		case errors.Is(err, ErrOnBehalfNotPerson):
			h.auditOnBehalfRefused(r, "on_behalf_not_person", username)
		case errors.Is(err, ErrOnBehalfUnavailable):
			h.auditOnBehalfRefused(r, "on_behalf_user_unavailable", username)
		}
		return nil, err
	}
	return person, nil
}

// auditOnBehalfDecisionRefused records a refused on-behalf decision with both identities; the errors that
// are not about who may vote (expired, no longer pending) leave no row.
func (h *Handler) auditOnBehalfDecisionRefused(r *http.Request, err error, decidedBy, via string) {
	var reason string
	switch {
	case errors.Is(err, ErrOnBehalfIssuer):
		reason = "on_behalf_key_issuer"
	case errors.Is(err, ErrAccountVoteLimit):
		reason = "service_account_vote_limit"
	case errors.Is(err, ErrSelfApproval):
		reason = "separation_of_duties"
	case errors.Is(err, ErrApproverLacksPerm):
		reason = "approver_permission"
	case errors.Is(err, ErrAlreadyDecided):
		reason = "already_decided"
	default:
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "approval.on_behalf_refused",
		Severity:   "warning",
		EntityType: "approval",
		EntityID:   chi.URLParam(r, "id"),
		Details:    fmt.Sprintf("reason=%s decided_by=%q via=%q", reason, decidedBy, via),
	})
}

func (h *Handler) auditOnBehalfRefused(r *http.Request, reason, username string) {
	if len(username) > 64 {
		username = username[:64]
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "approval.on_behalf_refused",
		Severity:   "warning",
		EntityType: "approval",
		EntityID:   chi.URLParam(r, "id"),
		Details:    fmt.Sprintf("reason=%s on_behalf_of=%q", reason, username),
	})
}

// HandleCancel lets the requester withdraw an open request.
func (h *Handler) HandleCancel(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	req, err := h.svc.Cancel(r.Context(), chi.URLParam(r, "id"), user.ID)
	if err != nil {
		h.writeError(w, r, "cancel", err)
		return
	}
	h.auditRequest(r, "approval.cancel", "info", req, "")
	response.OK(w, req)
}

// syncSources lets the plugins' approval-source routes feed the queue the caller is about to read:
// it pulls new proposals for a reader with approvals.view and delivers owed verdicts for one with
// approvals.decide, each through the key the plugin's route requires.
func (h *Handler) syncSources(r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		return
	}
	ctx := r.Context()
	holds := func(p rbac.Permission) bool {
		ok, err := h.holdsAny(ctx, user.ID, "", p)
		return err == nil && ok
	}
	if holds(PermApprovalsView) {
		for _, req := range h.sources.Pull(ctx, user) {
			h.announceSourced(r, req)
		}
	}
	if holds(PermApprovalsDecide) {
		h.sources.Deliver(ctx, user)
	}
}

// announceSourced audits and announces a request a plugin proposed, as the gate does for one it held.
func (h *Handler) announceSourced(r *http.Request, req *Request) {
	h.auditRequest(r, "approval.request", "warning", req, "source="+req.SourcePlugin)
	h.notifyApprovers(req)
}

func (h *Handler) auditRequest(r *http.Request, action, severity string, req *Request, extra string) {
	env := ""
	if req.EnvironmentID != nil {
		env = *req.EnvironmentID
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        action,
		Severity:      severity,
		EntityType:    "approval",
		EntityID:      req.ID,
		EntityName:    req.Category,
		Details:       fmt.Sprintf("%s %s requester=%s status=%s approvals=%d/%d %s", req.Method, req.RoutePattern, req.RequesterName, req.Status, req.ApprovalsCount, req.RequiredApprovers, extra),
		EnvironmentID: env,
	})
}

// notifyApprovers tells every holder of approvals.decide that a request waits.
func (h *Handler) notifyApprovers(req *Request) {
	if h.push == nil || req == nil {
		return
	}
	h.push.Notify(pushmsg.Notification{
		Title:    "Approval requested",
		Body:     fmt.Sprintf("%s asks to run %s on %s", req.RequesterName, req.Category, req.ResourceName),
		Severity: "warning",
		URL:      "/security?tab=approvals",
		Tag:      "approval-" + req.ID,
	}, pushmsg.Audience{Permission: PermApprovalsDecide})
}
