// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

var stackNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Handler serves the convert-to-Compose routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler builds the handler around a ready Service.
func NewHandler(app *router.AppDeps, svc *Service) *Handler { return &Handler{app: app, svc: svc} }

// HandlePreview generates the Compose file for the chosen containers without changing anything.
// POST /compose-convert/preview
func (h *Handler) HandlePreview(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req PreviewRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	envID := response.ParseEnvID(r)
	preview, err := h.svc.Preview(r.Context(), envID, req.ContainerIDs)
	if err != nil {
		h.fail(w, r, envID, "preview", ErrComposeGenFailed, err)
		return
	}
	response.NoStore(w)
	response.OK(w, preview)
}

// HandleAdopt creates a stack from the containers and recreates them under it, or only saves the
// stack when dryRun is set.
// POST /compose-convert/adopt
func (h *Handler) HandleAdopt(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req AdoptRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	req.StackName = strings.TrimSpace(req.StackName)
	if !stackNamePattern.MatchString(req.StackName) {
		response.BadRequestCode(w, r, i18n.ErrStackNameRequired)
		return
	}
	envID := response.ParseEnvID(r)
	res, err := h.svc.Adopt(r.Context(), envID, req)
	if err != nil {
		h.fail(w, r, envID, "adopt", ErrComposeGenAdoptFailed, err)
		return
	}
	action := "adopt_as_stack"
	if req.DryRun {
		action = "create"
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        action,
		Severity:      "warning",
		EntityType:    "stack",
		EntityName:    req.StackName,
		EnvironmentID: envID,
		Details:       "converted containers: " + strings.Join(res.Services, ", "),
	})
	response.OK(w, res)
}

// fail maps a service error to its i18n code; the real error is logged and only its redacted
// cause reaches the client.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, envID, op string, fallback i18n.MsgCode, err error) {
	switch {
	case errors.Is(err, ErrNoContainers):
		response.BadRequestCode(w, r, ErrComposeGenNoContainers)
	case errors.Is(err, ErrTooMany):
		response.BadRequestCode(w, r, ErrComposeGenTooMany)
	case errors.Is(err, ErrSelf):
		response.BadRequestCode(w, r, ErrComposeGenSelf)
	case errors.Is(err, ErrInProject):
		response.ConflictCode(w, r, ErrComposeGenInProject)
	case cerrdefs.IsNotFound(err):
		response.NotFoundCode(w, r, i18n.ErrContainerNotFound)
	case errors.Is(err, ErrRecreate):
		h.app.Logger.Error("convert to compose: stack start failed", "op", op, "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrComposeGenRecreateFailed, err)
	default:
		h.app.Logger.Error("convert to compose failed", "op", op, "env", envID, "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}
