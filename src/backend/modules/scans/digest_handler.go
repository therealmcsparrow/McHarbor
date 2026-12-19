// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// digestCode maps a validation error from the digest store onto its i18n code; ok is false for
// an error that is not a validation failure.
func digestCode(err error) (i18n.MsgCode, bool) {
	switch {
	case errors.Is(err, ErrDigestName):
		return ErrDigestNameRequired, true
	case errors.Is(err, ErrDigestCron):
		return ErrDigestCronInvalid, true
	case errors.Is(err, ErrDigestInterval):
		return ErrDigestIntervalTooShort, true
	case errors.Is(err, ErrDigestSeverity):
		return ErrDigestSeverityInvalid, true
	case errors.Is(err, ErrDigestNoChannel):
		return ErrDigestChannelRequired, true
	case errors.Is(err, ErrDigestUnknownChannel):
		return ErrDigestChannelUnknown, true
	case errors.Is(err, ErrDigestUnknownEnv):
		return ErrDigestEnvUnknown, true
	case errors.Is(err, ErrDigestNoContent):
		return ErrDigestContentRequired, true
	case errors.Is(err, ErrDigestTopN):
		return ErrDigestTopNInvalid, true
	default:
		return "", false
	}
}

// HandleListDigests returns every scan digest.
// GET /scans/digests
func (h *Handler) HandleListDigests(w http.ResponseWriter, r *http.Request) {
	items, err := h.digests.List(r.Context())
	if err != nil {
		h.app.Logger.Error("scans: listing digests failed", "error", err)
		response.InternalErrorCause(w, r, ErrDigestFailed, err)
		return
	}
	response.OK(w, items)
}

// HandleListDigestChannels returns the id, name and type of each enabled channel, for the digest form's picker.
// GET /scans/digests/channels
func (h *Handler) HandleListDigestChannels(w http.ResponseWriter, r *http.Request) {
	items, err := h.digests.Channels(r.Context())
	if err != nil {
		h.app.Logger.Error("scans: listing digest channels failed", "error", err)
		response.InternalErrorCause(w, r, ErrDigestFailed, err)
		return
	}
	response.OK(w, items)
}

// allowedScope reports whether the caller may read scans in every environment the digest names, or
// globally when it names none (all environments). Without it a digest would carry findings to a
// channel that the person who set it up cannot see. It answers 403 or 500 itself when it says no.
func (h *Handler) allowedScope(w http.ResponseWriter, r *http.Request, environments []string) bool {
	if len(cleanList(environments)) == 0 {
		user := auth.UserFromContext(r.Context())
		if user == nil {
			response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
			return false
		}
		allowed := user.ID == "system"
		if !allowed {
			var err error
			if allowed, err = h.app.RBACService.HasPermissionUnlessDenied(r.Context(), user.ID, "", PermScansView); err != nil {
				h.app.Logger.Error("scans: checking the global scan view grant failed", "error", err)
				response.InternalErrorCause(w, r, ErrDigestFailed, err)
				return false
			}
		}
		if !allowed {
			response.ForbiddenCode(w, r, ErrDigestScopeForbidden)
		}
		return allowed
	}
	for _, env := range cleanList(environments) {
		allowed, err := h.app.RBACService.AllowedOn(r, env, PermScansView)
		if err != nil {
			h.app.Logger.Error("scans: checking scan view on a digest environment failed", "env", env, "error", err)
			response.InternalErrorCause(w, r, ErrDigestFailed, err)
			return false
		}
		if !allowed {
			response.ForbiddenCode(w, r, ErrDigestScopeForbidden)
			return false
		}
	}
	return true
}

// HandleCreateDigest stores a new scan digest.
// POST /scans/digests
func (h *Handler) HandleCreateDigest(w http.ResponseWriter, r *http.Request) {
	var in DigestInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.allowedScope(w, r, in.Environments) {
		return
	}
	d, err := h.digests.Create(r.Context(), in)
	if err != nil {
		h.digestFailure(w, r, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "create", EntityType: "scan_digest", EntityID: d.ID, EntityName: d.Name, Details: d.Cron})
	response.Created(w, d)
}

// HandleUpdateDigest replaces a scan digest.
// PUT /scans/digests/{digestId}
func (h *Handler) HandleUpdateDigest(w http.ResponseWriter, r *http.Request) {
	var in DigestInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.allowedScope(w, r, in.Environments) {
		return
	}
	d, err := h.digests.Update(r.Context(), chi.URLParam(r, "digestId"), in)
	if err != nil {
		h.digestFailure(w, r, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "update", EntityType: "scan_digest", EntityID: d.ID, EntityName: d.Name, Details: d.Cron})
	response.OK(w, d)
}

// HandleDeleteDigest removes a scan digest.
// DELETE /scans/digests/{digestId}
func (h *Handler) HandleDeleteDigest(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "digestId")
	existing, err := h.digests.Get(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("scans: reading digest failed", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrDigestFailed, err)
		return
	}
	if existing == nil {
		response.NotFoundCode(w, r, ErrDigestNotFound)
		return
	}
	if _, err := h.digests.Delete(r.Context(), id); err != nil {
		h.app.Logger.Error("scans: deleting digest failed", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrDigestFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "delete", EntityType: "scan_digest", EntityID: id, EntityName: existing.Name})
	response.OKMsg(w, r, MsgDigestDeleted)
}

// digestFailure answers a failed digest save: a validation error names its code, a missing digest
// is a 404 and anything else is logged and answered as a server error.
func (h *Handler) digestFailure(w http.ResponseWriter, r *http.Request, err error) {
	if code, ok := digestCode(err); ok {
		response.BadRequestCode(w, r, code)
		return
	}
	if errors.Is(err, ErrDigestMissing) {
		response.NotFoundCode(w, r, ErrDigestNotFound)
		return
	}
	h.app.Logger.Error("scans: saving digest failed", "error", err)
	response.InternalErrorCause(w, r, ErrDigestFailed, err)
}
