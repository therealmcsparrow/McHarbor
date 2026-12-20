// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// AuditActionStepUpReplayed is written when the route accepts the one replay of a parked call. The
// park itself is audited by the approvals module as approval.request, the decision as
// approval.approve or approval.deny, and the replay there as approval.execute.
const AuditActionStepUpReplayed = "data_root.step_up.replayed"

// StepUpCategory is the approvals-queue category a parked move start or early delete carries.
const StepUpCategory = "data_root.move"

// ReasonApprovalRequired is the data.reason of a parked call, the same machine reason the approvals
// gate answers a held call with, so one client check covers both.
const ReasonApprovalRequired = "approval_required"

// maxParkBody bounds the body read before parking; a move start body is a root and a short item list.
const maxParkBody = 1 << 20

// Parked is the data of the 202 a parked call answers with.
type Parked struct {
	Reason            string `json:"reason"`
	ApprovalID        string `json:"approvalId"`
	Category          string `json:"category"`
	StepUpScope       string `json:"stepUpScope"`
	RequiredApprovers int    `json:"requiredApprovers"`
	ExpiresAt         string `json:"expiresAt"`
}

// readBody reads the request body once and puts it back, so it can be both parked byte for byte and decoded.
func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxParkBody+1))
	if err != nil {
		return nil, fmt.Errorf("reading request body: %w", err)
	}
	if len(body) > maxParkBody {
		return nil, fmt.Errorf("request body over %d bytes", maxParkBody)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

// requestPath is the path with its query, exactly as the approvals module stores and replays it.
func requestPath(r *http.Request) string {
	if r.URL.RawQuery != "" {
		return r.URL.Path + "?" + r.URL.RawQuery
	}
	return r.URL.Path
}

// stepUp decides whether a call guarded by the data_root.move step-up may run, and answers the
// caller itself when it may not. In order: the one replay of an approved park runs; a session with a
// live window runs; an API key, which can hold no window, is parked for an approver who steps up in
// its place (202); anything else is refused with 403 err.auth.sudo_required, as before.
func (h *Handler) stepUp(w http.ResponseWriter, r *http.Request, body []byte, resource string) bool {
	if marker, ok := approvalsc.StepUpReplayFrom(r.Context()); ok {
		spent, err := approvalsc.ConsumeStepUpReplay(r.Context(), h.svc.parker, dr.SudoScopeMove, r.Method, requestPath(r))
		if err != nil {
			h.app.Logger.Error("dataroot: spending a step-up replay", "approval", marker.ApprovalID, "error", err)
			response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
			return false
		}
		if !spent {
			// A marker that does not spend is a reuse, an expired or a forged one: never a window.
			response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
			return false
		}
		envID := chi.URLParam(r, "envId")
		h.audit(r, audit.Entry{
			Action: AuditActionStepUpReplayed, Severity: "warning", EntityType: "environment", EntityID: envID,
			EntityName: resource, EnvironmentID: envID,
			Details: fmt.Sprintf("approval=%s %s %s", marker.ApprovalID, r.Method, r.URL.Path),
		})
		return true
	}
	if h.sudoWindow(r) {
		return true
	}
	key := rbac.APIKeyFromContext(r.Context())
	if key == nil || h.svc.parker == nil {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return false
	}
	user := auth.RequireAuth(r)
	parked, err := h.svc.parker.Park(r.Context(), approvalsc.Parking{
		Scope: dr.SudoScopeMove, Category: StepUpCategory, RequesterID: user.ID, RequesterName: user.Username,
		APIKeyID: key.KeyID, EnvironmentID: chi.URLParam(r, "envId"), Method: r.Method, Path: requestPath(r),
		RoutePattern: routePattern(r), ResourceName: resource, Body: body, ApproverPermission: string(PermDataRootMove),
	})
	if err != nil {
		h.app.Logger.Error("dataroot: parking a step-up call", "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return false
	}
	response.ErrCodeWithData(w, r, http.StatusAccepted, ErrDataRootStepUpParked, Parked{
		Reason: ReasonApprovalRequired, ApprovalID: parked.ID, Category: StepUpCategory, StepUpScope: dr.SudoScopeMove,
		RequiredApprovers: parked.RequiredApprovers, ExpiresAt: parked.ExpiresAt.UTC().Format(time.RFC3339),
	})
	return false
}

// routePattern is the chi pattern the request matched, shown to approvers in place of raw ids.
func routePattern(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		return rctx.RoutePattern()
	}
	return ""
}
