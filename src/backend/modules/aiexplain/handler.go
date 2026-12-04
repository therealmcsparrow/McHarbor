// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package aiexplain

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the explain routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// HandleStatus reports whether an AI provider is configured, so the UI can hide Explain entirely.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	response.OK(w, StatusResult{Available: h.svc.Model != nil && h.svc.Model.Available(r.Context())})
}

// HandleExplain explains one failing object; the route has already checked ai_assistant.use and the
// object's own view key.
func (h *Handler) HandleExplain(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var req Request
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if req.ID == "" || len(req.ID) > 256 {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	req.EnvID = response.ParseEnvID(r)
	res, err := h.svc.Explain(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnsupportedKind):
			response.BadRequestCode(w, r, ErrAIExplainUnsupportedKind)
		case errors.Is(err, ErrSubjectNotFound):
			response.NotFoundCode(w, r, ErrAIExplainNotFound)
		default:
			h.app.Logger.Error("ai explain failed", "user", user.Username, "kind", req.Kind, "env", req.EnvID, "error", err)
			response.InternalErrorCause(w, r, ErrAIExplainFailed, err)
		}
		return
	}
	if h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "ai.explain", EntityType: req.Kind, EntityID: req.ID, EnvironmentID: req.EnvID,
			Details: "evidence redacted and sent to the default AI connection",
		})
	}
	response.OK(w, res)
}
