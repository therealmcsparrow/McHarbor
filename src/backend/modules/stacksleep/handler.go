// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// RequestAuditor writes the audit entry of a request.
type RequestAuditor interface {
	Log(r *http.Request, e audit.Entry)
}

// Handler serves the sleep policy API.
type Handler struct {
	svc   *Service
	audit RequestAuditor
	log   *slog.Logger
}

// NewHandler builds the handler; audit and log may be nil.
func NewHandler(svc *Service, auditor RequestAuditor, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{svc: svc, audit: auditor, log: log}
}

// fail maps a service error onto a status and code; the raw cause is logged, never returned bare.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, ErrPolicyInvalid):
		response.BadRequestCode(w, r, ErrSleepInvalid)
	case errors.Is(err, ErrWakeURLInvalid):
		response.BadRequestCode(w, r, ErrSleepWakeURL)
	case errors.Is(err, ErrStackUnknown):
		response.NotFoundCode(w, r, ErrSleepNotFound)
	case errors.Is(err, ErrSelfStack), errors.Is(err, stacksc.ErrStackIsSelf):
		response.ConflictCode(w, r, ErrSleepSelf)
	case errors.Is(err, ErrNoIngress):
		response.ConflictCode(w, r, ErrSleepNoIngress)
	case errors.Is(err, ErrWakeNetworkJoined):
		response.ConflictCode(w, r, ErrSleepWakeNetwork)
	case errors.Is(err, ErrNoRoute):
		response.ConflictCause(w, r, ErrSleepNoRoute, err)
	case errors.Is(err, stacksc.ErrScaleBusy):
		response.ConflictCode(w, r, ErrSleepBusy)
	default:
		h.log.Error("stacksleep: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, ErrSleepFailed, err)
	}
}

// HandleGet returns a stack's sleep policy and state.
// GET /stack-sleep/stacks/{name}
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	v, err := h.svc.View(r.Context(), user.ID, chi.URLParam(r, "name"))
	if err != nil {
		h.fail(w, r, "reading a sleep policy", err)
		return
	}
	response.OK(w, v)
}

// HandleSet saves a stack's sleep policy. The route needs stacks.sleep.manage on the stack.
// PUT /stack-sleep/stacks/{name}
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
	p.StackName = chi.URLParam(r, "name")
	rec, err := h.svc.Set(r.Context(), user.ID, p)
	if err != nil {
		h.fail(w, r, "saving a sleep policy", err)
		return
	}
	if h.audit != nil {
		h.audit.Log(r, audit.Entry{
			Action: "stack.sleep_policy_update", EntityType: "stack", EntityName: rec.StackName, EnvironmentID: rec.EnvironmentID,
			Details: fmt.Sprintf("enabled=%t idle=%dm hold=%ds wake=%s", rec.Enabled, rec.IdleMinutes, rec.HoldSeconds, rec.WakeURL),
		})
	}
	response.OK(w, rec)
}

// HandleWake wakes a sleeping stack by hand and answers once it is up.
// POST /stack-sleep/stacks/{name}/wake
func (h *Handler) HandleWake(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	envID, err := h.svc.WakeNow(r.Context(), user.ID, user.Username, name)
	if err != nil {
		if errors.Is(err, ErrStackUnknown) || errors.Is(err, stacksc.ErrScaleBusy) {
			h.fail(w, r, "waking a stack", err)
			return
		}
		h.log.Error("stacksleep: waking a stack failed", "stack", name, "error", err)
		response.InternalErrorCause(w, r, ErrSleepWakeFailed, err)
		return
	}
	if h.audit != nil {
		h.audit.Log(r, audit.Entry{Action: "stack.wake_request", EntityType: "stack", EntityName: name, EnvironmentID: envID, Details: "woken by hand"})
	}
	response.OKMsg(w, r, MsgSleepWoken)
}
