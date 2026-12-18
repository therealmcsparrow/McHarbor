// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the autoscaling API.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler builds the handler over the shared deps and the policy service.
func NewHandler(app *router.AppDeps, svc *Service) *Handler { return &Handler{app: app, svc: svc} }

// failPolicy maps a service error onto a status and code; the raw cause is logged, never returned bare.
func (h *Handler) failPolicy(w http.ResponseWriter, r *http.Request, op string, err error) {
	var ns *stacksc.NotScalableError
	switch {
	case errors.Is(err, ErrPolicyInvalid):
		response.BadRequestCause(w, r, ErrAutoscalerInvalid, err)
	case errors.Is(err, ErrStackUnknown), errors.Is(err, ErrNoPolicy):
		response.NotFoundCode(w, r, ErrAutoscalerNotFound)
	case errors.As(err, &ns):
		response.ConflictCode(w, r, notScalableCode(ns.Reason))
	default:
		h.app.Logger.Error("autoscaler: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, ErrAutoscalerFailed, err)
	}
}

func notScalableCode(reason string) i18n.MsgCode {
	switch reason {
	case stacksc.RefusalContainerName:
		return ErrAutoscalerContainerName
	case stacksc.RefusalFixedPorts:
		return ErrAutoscalerFixedPorts
	default:
		return ErrAutoscalerSelf
	}
}

// HandleGet returns a stack's services with their autoscaling policies.
// GET /autoscaler/stacks/{name}
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.View(r.Context(), chi.URLParam(r, "name"))
	if err != nil {
		h.failPolicy(w, r, "reading a stack's policies", err)
		return
	}
	response.OK(w, view)
}

// HandleSet saves one service's policy. The route needs stacks.autoscale.manage on the stack.
// PUT /autoscaler/stacks/{name}/services/{service}
func (h *Handler) HandleSet(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var p Policy
	if err := response.DecodeBody(r, &p); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	p.StackName, p.Service = chi.URLParam(r, "name"), chi.URLParam(r, "service")
	rec, err := h.svc.Set(r.Context(), user.ID, p)
	if err != nil {
		h.failPolicy(w, r, "saving a policy", err)
		return
	}
	logSaved(h.app.Logger, rec)
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "stack.autoscale_policy_update", EntityType: "stack", EntityName: rec.StackName, EnvironmentID: rec.EnvironmentID,
		Details: fmt.Sprintf("service=%s enabled=%t min=%d max=%d cpu=%.0f memory=%.0f rps=%.0f up=%ds down=%ds", rec.Service, rec.Enabled,
			rec.MinReplicas, rec.MaxReplicas, rec.CPUTarget, rec.MemoryTarget, rec.RPSTarget, rec.ScaleUpCooldownSec, rec.ScaleDownCooldownSec),
	})
	response.OK(w, rec)
}

// HandleDelete removes one service's policy, which turns autoscaling off for it.
// DELETE /autoscaler/stacks/{name}/services/{service}
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name, service := chi.URLParam(r, "name"), chi.URLParam(r, "service")
	if err := h.svc.Remove(r.Context(), user.ID, name, service); err != nil {
		h.failPolicy(w, r, "removing a policy", err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "stack.autoscale_policy_delete", Severity: "warning", EntityType: "stack", EntityName: name,
		Details: "service=" + service,
	})
	response.OKMsg(w, r, MsgAutoscalerSaved)
}
