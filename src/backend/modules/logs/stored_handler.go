// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"errors"
	"net/http"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// storedRequest is the requester and the environment a stored-log call runs as. The environment
// is the one RequirePermission checked logs.view against, never one taken from the body.
type storedRequest struct {
	user  *auth.User
	envID string
}

// storedRequester reads the authenticated user and the pinned environment, writing the refusal.
func storedRequester(w http.ResponseWriter, r *http.Request) (storedRequest, bool) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return storedRequest{}, false
	}
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrLogsStoredEnvRequired)
		return storedRequest{}, false
	}
	return storedRequest{user: user, envID: envID}, true
}

// HandleStored searches one environment's stored logs through the loaded log store.
func (h *Handler) HandleStored(w http.ResponseWriter, r *http.Request) {
	req, ok := storedRequester(w, r)
	if !ok {
		return
	}
	store, ok := h.stored.store()
	if !ok {
		response.NotFoundCode(w, r, ErrLogsStoreMissing)
		return
	}
	q, err := parseStoredQuery(r.URL.Query(), store.Filters, time.Now().UTC())
	if err != nil {
		h.storedInvalid(w, r, err)
		return
	}
	page, err := h.stored.query(r.Context(), req, q)
	if err != nil {
		h.storedFailed(w, r, "stored log query failed", req, err, ErrLogsStoredFailed)
		return
	}
	response.NoStore(w)
	response.OK(w, page)
}

// HandleStoredLabels lists the values each declared filter label takes in the time range.
func (h *Handler) HandleStoredLabels(w http.ResponseWriter, r *http.Request) {
	req, ok := storedRequester(w, r)
	if !ok {
		return
	}
	store, ok := h.stored.store()
	if !ok {
		response.NotFoundCode(w, r, ErrLogsStoreMissing)
		return
	}
	q, err := parseStoredQuery(r.URL.Query(), store.Filters, time.Now().UTC())
	if err != nil {
		h.storedInvalid(w, r, err)
		return
	}
	labels, err := h.stored.labels(r.Context(), req, q)
	if err != nil {
		h.storedFailed(w, r, "stored log labels failed", req, err, ErrLogsStoredFailed)
		return
	}
	response.NoStore(w)
	response.OK(w, labels)
}

// HandleShipperTargets lists the clusters a pod-log shipper can be applied to.
func (h *Handler) HandleShipperTargets(w http.ResponseWriter, r *http.Request) {
	req, ok := storedRequester(w, r)
	if !ok {
		return
	}
	targets, err := h.stored.targets(r.Context(), req)
	if err != nil {
		h.storedFailed(w, r, "listing shipper targets failed", req, err, ErrLogsShipperApplyFailed)
		return
	}
	response.OK(w, targets)
}

// HandleShipperApply applies the log store's pod-log shipper manifest for this environment
// through the loaded Kubernetes applier. Both plugins check their own key against the requester.
func (h *Handler) HandleShipperApply(w http.ResponseWriter, r *http.Request) {
	req, ok := storedRequester(w, r)
	if !ok {
		return
	}
	target, err := h.stored.apply(r.Context(), req)
	if err != nil {
		h.storedFailed(w, r, "applying the log shipper manifest failed", req, err, ErrLogsShipperApplyFailed)
		return
	}
	if h.app != nil && h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "logs.stored.shipper_applied", Severity: "warning", EntityType: "log_shipper",
			EntityID: req.envID, EntityName: target, EnvironmentID: req.envID,
		})
	}
	response.OKMsg(w, r, MsgLogsShipperApplied)
}

// storedInvalid answers a search the host refused before calling the store.
func (h *Handler) storedInvalid(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errStoredRange) {
		response.BadRequestCause(w, r, ErrLogsStoredRange, err)
		return
	}
	response.BadRequestCause(w, r, ErrLogsStoredInvalid, err)
}

// storedFailed logs a failed capability call and answers with a host code. A plugin's 403 stays
// a 403 without detail; its 400 stays a 400; anything else is the store or applier failing.
func (h *Handler) storedFailed(w http.ResponseWriter, r *http.Request, msg string, req storedRequest, err error, fallback i18n.MsgCode) {
	if h.app != nil && h.app.Logger != nil {
		h.app.Logger.Error(msg, "env", req.envID, "error", err)
	}
	var refusal *pluginRefusal
	switch {
	case errors.Is(err, errNoLogStore):
		response.NotFoundCode(w, r, ErrLogsStoreMissing)
	case errors.Is(err, errNoApplier):
		response.NotFoundCode(w, r, ErrLogsApplierMissing)
	case errors.Is(err, errKeyDenied):
		response.ForbiddenCode(w, r, ErrLogsStoredDenied)
	case errors.As(err, &refusal) && (refusal.Status == http.StatusForbidden || refusal.Status == http.StatusUnauthorized):
		response.ForbiddenCode(w, r, ErrLogsStoredDenied)
	case errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest:
		response.BadRequestCause(w, r, ErrLogsStoredInvalid, err)
	case errors.As(err, &refusal) && refusal.Status == http.StatusNotFound:
		response.NotFoundCause(w, r, fallback, err)
	default:
		response.ErrCodeCause(w, r, http.StatusBadGateway, fallback, err)
	}
}
