// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// deployHooksWriteGates is what saving a hook needs: stacks.hooks.manage on the stack,
// workflows.view to pick from the workflow list, and workflows.run, because the hook starts
// that workflow as the system on every deploy.
func deployHooksWriteGates(svc *rbac.Service) []func(http.Handler) http.Handler {
	return []func(http.Handler) http.Handler{
		rbac.RequireStackPermission(svc, PermStacksHooksManage, "name"),
		rbac.RequirePermission(svc, rbac.PermWorkflowsView),
		rbac.RequirePermission(svc, permWorkflowsRun),
	}
}

// writeHookRefusal answers a deploy a hook or a loop guard stopped. The message names the
// workflow, the data carries its id and the run id so the screen can link the run, and the detail
// is the redacted sentence that names them too.
func writeHookRefusal(w http.ResponseWriter, r *http.Request, ref *HookRefusal) {
	lang := i18n.FromContext(r.Context())
	msg := i18n.T(lang, ref.Code)
	if ref.Code == ErrStackDeployRefusedByHook {
		msg = i18n.Tf(lang, ref.Code, ref.WorkflowName)
	}
	status := http.StatusConflict
	if ref.Code == ErrStackDeployLoopCheckFailed {
		status = http.StatusServiceUnavailable
	}
	writeEnvelope(w, status, response.APIResponse{
		Success: false, Error: msg, Code: string(ref.Code), Detail: response.DetailFor(r, ref, msg),
		Data: map[string]string{
			"outcome": ref.Outcome, "workflowId": ref.WorkflowID, "workflowName": ref.WorkflowName, "runId": ref.RunID,
		},
		RequestID: requestid.From(r.Context()),
	})
}

func writeEnvelope(w http.ResponseWriter, status int, body response.APIResponse) {
	body.Version = response.EnvelopeVersion
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Debug("stacks: writing a response failed", "error", err)
	}
}

// writeComposeHookRefusal answers a compose result a hook stopped, and reports whether it did.
func writeComposeHookRefusal(w http.ResponseWriter, r *http.Request, result *ComposeResult) bool {
	if result == nil || result.HookRefusal == nil {
		return false
	}
	writeHookRefusal(w, r, result.HookRefusal)
	return true
}

// writeHookRefusalError answers an error carrying a HookRefusal, and reports whether it did.
func writeHookRefusalError(w http.ResponseWriter, r *http.Request, err error) bool {
	var ref *HookRefusal
	if !errors.As(err, &ref) {
		return false
	}
	writeHookRefusal(w, r, ref)
	return true
}

// discardWriter takes the response of a handler that runs after its request was answered.
type discardWriter struct {
	header http.Header
	status int
}

func (d *discardWriter) Header() http.Header {
	if d.header == nil {
		d.header = http.Header{}
	}
	return d.header
}
func (d *discardWriter) Write(b []byte) (int, error) { return len(b), nil }
func (d *discardWriter) WriteHeader(status int)      { d.status = status }

// deployAsync runs a stack deploy action in the background when the stack has a before-deploy
// hook, which can take far longer than a request may: the caller gets 202 with the deploy's
// history id at once and follows it there. A stack without a hook runs the action in the request
// as before. A deploy the stack already refuses (a loop, another deploy waiting) is answered 409
// in the request.
func (h *Handler) deployAsync(action stacksc.DeployAction, op string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		if !h.guardSelfStack(w, r, name, op) {
			return
		}
		prepared, ref, err := h.service.BeginAsyncDeploy(r.Context(), name, response.ParseEnvID(r), action)
		if err != nil {
			h.app.Logger.Error("stacks: admitting a deploy failed", "name", name, "error", err)
			response.InternalErrorCause(w, r, ErrStackDeployFailed, err)
			return
		}
		if ref != nil {
			writeHookRefusal(w, r, ref)
			return
		}
		if prepared == nil {
			next(w, r)
			return
		}
		// The request ends with the 202, so the job gets a context that outlives it and keeps
		// its values (the actor, the language), and a route context of its own: chi recycles the
		// request's when the handler returns.
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("name", name)
		bg := context.WithValue(prepared.Context(context.WithoutCancel(r.Context())), chi.RouteCtxKey, rctx)
		job := r.WithContext(bg)
		// goroutine lifecycle: it ends when the action returns; the hook's own timeout and compose's bound it.
		go func() {
			defer prepared.Abandon(bg)
			sink := &discardWriter{}
			next(sink, job)
			if sink.status >= http.StatusBadRequest {
				h.app.Logger.Warn("stacks: a background deploy ended with an error response", "name", name, "status", sink.status)
			}
		}()
		writeEnvelope(w, http.StatusAccepted, response.APIResponse{
			Success: true, Message: i18n.T(i18n.FromContext(r.Context()), MsgStackDeployAccepted),
			Code: string(MsgStackDeployAccepted), Data: map[string]any{"async": true, "deployId": prepared.ID()},
			RequestID: requestid.From(r.Context()),
		})
	}
}

// HandleGetDeployHooks returns a stack's deploy hooks.
// GET /stacks/{name}/hooks
func (h *Handler) HandleGetDeployHooks(w http.ResponseWriter, r *http.Request) {
	view, err := h.service.DeployHooks(r.Context(), chi.URLParam(r, "name"))
	if err != nil {
		h.app.Logger.Error("failed to read deploy hooks", "name", chi.URLParam(r, "name"), "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
		return
	}
	if view == nil {
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
		return
	}
	response.OK(w, view)
}

// HandlePutDeployHooks replaces a stack's deploy hooks. The route requires stacks.hooks.manage on
// the stack, workflows.view and workflows.run, and the service checks workflows.run again.
// PUT /stacks/{name}/hooks
func (h *Handler) HandlePutDeployHooks(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	var in DeployHooks
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	before, err := h.service.DeployHooks(r.Context(), name)
	if err != nil {
		h.app.Logger.Error("failed to read deploy hooks", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
		return
	}
	if before == nil {
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
		return
	}
	view, err := h.service.SetDeployHooks(r.Context(), name, in)
	switch {
	case errors.Is(err, ErrHooksInvalid):
		response.BadRequestCause(w, r, ErrStackHooksInvalid, err)
		return
	case errors.Is(err, ErrHooksForbidden):
		response.ForbiddenCode(w, r, ErrStackHooksNeedRun)
		return
	case errors.Is(err, ErrHooksUnavailable):
		response.ServiceUnavailableCode(w, r, ErrStackHooksUnavailable)
		return
	case err != nil:
		h.app.Logger.Error("failed to save deploy hooks", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "stack.hooks_update", EntityType: "stack", EntityName: name,
		Details: fmt.Sprintf("before=%s timeout=%ds onFailure=%s after=%s when=%s",
			view.BeforeWorkflowID, view.BeforeTimeoutSeconds, view.BeforeOnFailure, view.AfterWorkflowID, view.AfterWhen),
		StateBefore: fmt.Sprintf("before=%s after=%s", before.BeforeWorkflowID, before.AfterWorkflowID),
	})
	response.OK(w, view)
}

// HandleDeployHistory lists a stack's latest deploys with their hook runs.
// GET /stacks/{name}/deploys
func (h *Handler) HandleDeployHistory(w http.ResponseWriter, r *http.Request) {
	records, err := h.service.DeployHistory(r.Context(), chi.URLParam(r, "name"), 25)
	if err != nil {
		h.app.Logger.Error("failed to read deploy history", "name", chi.URLParam(r, "name"), "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
		return
	}
	if records == nil {
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
		return
	}
	response.OK(w, records)
}
