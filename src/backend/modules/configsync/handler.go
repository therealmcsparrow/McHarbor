// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// maxRequestBytes bounds a plan or apply body: a base64 zip of MaxBundleBytes
// plus the JSON around it.
const maxRequestBytes = MaxBundleBytes*2 + 64<<10

// Handler serves export, plan and apply.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler builds the handler over a service whose kinds main.go wired.
func NewHandler(app *router.AppDeps, svc *Service) *Handler {
	return &Handler{app: app, svc: svc}
}

// authorizer answers per-kind permission questions as the requesting principal,
// so an API key's narrowed grants and an elevation both count.
func (h *Handler) authorizer(r *http.Request) Authorizer {
	return func(_ context.Context, envID string, perm rbac.Permission) (bool, error) {
		if perm == "" {
			return false, nil
		}
		return h.app.RBACService.AllowedOn(r, envID, perm)
	}
}

// recordRun stores the apply in the run history. A failed insert is logged and
// dropped: the configuration has already changed, and the audit rows remain.
func (h *Handler) recordRun(r *http.Request, req ApplyRequest, started time.Time, result ApplyResult, applyErr error) {
	user := auth.RequireAuth(r)
	if user == nil {
		return
	}
	run := ApplyRun(user.ID, user.Username, req.Prune, req.Fingerprint, started, time.Now(), result, applyErr)
	if _, err := h.svc.Runs().Record(r.Context(), run); err != nil {
		h.app.Logger.Error("config sync: recording the run failed", "error", err)
	}
}

// HandleRuns pages the recorded applies, newest first. The route's global
// config_sync.view key is the only gate, as runs are not environment-scoped.
func (h *Handler) HandleRuns(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	q := r.URL.Query()
	from, to, err := ParseRunRange(q.Get("from"), q.Get("to"))
	if err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	page, perPage := response.ParsePagination(r)
	out, err := h.svc.Runs().ListRuns(r.Context(), RunQuery{
		Mode: q.Get("mode"), Status: q.Get("status"), From: from, To: to, Limit: perPage, Offset: (page - 1) * perPage,
	})
	if err != nil {
		h.app.Logger.Error("config sync: listing runs failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncRunsFailed, err)
		return
	}
	response.OK(w, out)
}

// HandleKinds lists the kinds that can be exported and imported.
func (h *Handler) HandleKinds(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, h.svc.Kinds())
}

// HandleExport writes the requested kinds as a YAML stream or a zip of files.
func (h *Handler) HandleExport(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var kinds []string
	for _, v := range r.URL.Query()["kind"] {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				kinds = append(kinds, p)
			}
		}
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = FormatYAML
	}
	if format != FormatYAML && format != FormatZip {
		response.BadRequestCode(w, r, ErrConfigSyncInvalidBundle)
		return
	}
	docs, err := h.svc.Export(r.Context(), kinds, h.authorizer(r))
	if err != nil {
		if errors.Is(err, ErrUnknownKind) {
			response.BadRequestCause(w, r, ErrConfigSyncUnknownKind, err)
			return
		}
		h.app.Logger.Error("config sync: export failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncExportFailed, err)
		return
	}
	var body []byte
	contentType, ext := "application/yaml", "yaml"
	if format == FormatZip {
		body, err = EncodeZip(docs, h.svc.Dir)
		contentType, ext = "application/zip", "zip"
	} else {
		body, err = EncodeStream(docs)
	}
	if err != nil {
		h.app.Logger.Error("config sync: encoding export failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncExportFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "config_sync.export", Severity: "info", EntityType: "config_sync",
		Details: fmt.Sprintf("%d documents (%s)", len(docs), strings.Join(kinds, ",")),
	})
	filename := fmt.Sprintf("mcharbor-config-%s.%s", time.Now().UTC().Format("20060102-1504"), ext)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		h.app.Logger.Debug("config sync: writing export interrupted", "error", err)
	}
}

// decodeBundle reads a request's bundle, answering the error itself.
func (h *Handler) decodeBundle(w http.ResponseWriter, r *http.Request, format, content string) ([]Doc, bool) {
	docs, err := DecodeBundle(format, content)
	switch {
	case errors.Is(err, ErrBundleTooBig):
		response.BadRequestCode(w, r, ErrConfigSyncBundleTooLarge)
		return nil, false
	case err != nil:
		response.BadRequestCause(w, r, ErrConfigSyncInvalidBundle, err)
		return nil, false
	}
	return docs, true
}

// refuseApply answers the engine's three refusals and reports whether it did.
func (h *Handler) refuseApply(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrStalePlan):
		response.ConflictCode(w, r, ErrConfigSyncStalePlan)
	case errors.Is(err, ErrPlanInvalid):
		response.BadRequestCode(w, r, ErrConfigSyncPlanInvalid)
	case errors.Is(err, ErrWideningNotAccepted):
		response.ConflictCode(w, r, ErrConfigSyncWideningNotAccepted)
	default:
		return false
	}
	return true
}

// HandlePlan compares an uploaded bundle with the current state. It changes nothing.
func (h *Handler) HandlePlan(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var req PlanRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	docs, ok := h.decodeBundle(w, r, req.Format, req.Content)
	if !ok {
		return
	}
	plan, err := h.svc.Plan(r.Context(), docs, req.Prune, h.authorizer(r))
	if err != nil {
		h.app.Logger.Error("config sync: plan failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncPlanFailed, err)
		return
	}
	response.OK(w, plan)
}

// HandleApply re-plans the bundle, refuses a stale or invalid plan, and applies
// every step the caller holds the kind's own key for. Each step is audited.
func (h *Handler) HandleApply(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var req ApplyRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	docs, ok := h.decodeBundle(w, r, req.Format, req.Content)
	if !ok {
		return
	}
	started := time.Now()
	rolesTouched := false
	auditStep := func(k Kind, res StepResult) {
		severity := stepSeverity(res)
		id := res.EntityID
		if id == "" {
			id = res.ID
		}
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "config_sync." + res.Action, Severity: severity, EntityType: k.AuditEntity(),
			EntityID: id, EntityName: res.Name, EnvironmentID: res.EnvironmentID,
			Details: fmt.Sprintf("status=%s fingerprint=%s", res.Status, req.Fingerprint),
		})
		if k.Permissions().Manage == rbac.PermRolesManage && res.Status == StatusApplied {
			rolesTouched = true
		}
	}
	result, err := h.svc.ApplyAccepting(r.Context(), docs, req.Prune, req.Fingerprint, req.AcceptWidening, h.authorizer(r), auditStep)
	h.recordRun(r, req, started, result, err)
	if h.refuseApply(w, r, err) {
		return
	}
	if err != nil {
		h.app.Logger.Error("config sync: apply failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncApplyFailed, err)
		return
	}
	if rolesTouched {
		h.app.RBACService.InvalidateCache("")
	}
	severity := "success"
	if result.Failed > 0 {
		severity = "error"
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "config_sync.apply", Severity: severity, EntityType: "config_sync", EntityID: req.Fingerprint,
		Details: fmt.Sprintf("applied=%d skipped=%d failed=%d prune=%t", result.Applied, result.Skipped, result.Failed, req.Prune),
	})
	response.OK(w, result)
}
