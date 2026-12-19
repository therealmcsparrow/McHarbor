// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

type pluginLogger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
	Debug(msg string, args ...any)
}

type auditSink interface {
	Emit(event string, fields map[string]any) error
}

// Handler serves the plugin's routes. It is created before Init so the route
// table captures a stable object; attach wires the dependencies afterwards.
type Handler struct {
	svc    *Service
	logger pluginLogger
	audits auditSink
	rbac   permChecker
}

func (h *Handler) attach(svc *Service, logger pluginLogger, audits auditSink) {
	h.svc, h.logger, h.audits = svc, logger, audits
}

func (h *Handler) log(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Error(msg, args...)
	}
}

// audit records one mutation as plugin.ingress.<entity>.<action>. Secrets
// are never part of the fields.
func (h *Handler) audit(r *http.Request, entity, action, id, name, envID, severity string) {
	if h.audits == nil {
		return
	}
	fields := map[string]any{
		"entity_type": entity, "entity_id": id, "entity_name": name,
		"environment_id": envID, "severity": severity,
	}
	if u := auth.RequireAuth(r); u != nil {
		fields["user_id"], fields["username"] = u.ID, u.Username
	}
	if err := h.audits.Emit("plugin.ingress."+entity+"."+action, fields); err != nil {
		h.log("ingress: audit emit failed", "error", err)
	}
}

// guard authenticates and resolves the environment, writing the failure itself.
func (h *Handler) guard(w http.ResponseWriter, r *http.Request) (string, bool) {
	if auth.RequireAuth(r) == nil {
		response.Err(w, r, http.StatusUnauthorized, i18n.ErrUnauthorized)
		return "", false
	}
	envID := response.EnvID(r)
	if envID == "" {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrNoEnvironment)
		return "", false
	}
	return envID, true
}

// fail maps a service error onto a status and i18n code; the raw error is logged.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode, msg string, args ...any) {
	h.log(msg, append(args, "error", err)...)
	var pc *PortConflictError
	switch {
	case errors.As(err, &pc):
		response.ErrCause(w, r, http.StatusConflict, i18n.ErrPortInUse, err)
	case errors.Is(err, ErrInvalidHost):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidHost)
	case errors.Is(err, ErrInvalidPath):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidPath)
	case errors.Is(err, ErrInvalidTarget):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidTarget)
	case errors.Is(err, ErrInvalidPort):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidPort)
	case errors.Is(err, ErrInvalidAuth):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidAuthUser)
	case errors.Is(err, ErrWeakPassword):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrWeakPassword)
	case errors.Is(err, ErrInvalidIP):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidIP)
	case errors.Is(err, ErrInvalidEmail):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidEmail)
	case errors.Is(err, ErrRouteNotFound):
		response.Err(w, r, http.StatusNotFound, i18n.ErrRouteNotFound)
	case errors.Is(err, ErrRouteExists):
		response.Err(w, r, http.StatusConflict, i18n.ErrRouteExists)
	case errors.Is(err, ErrRoutePrefixTaken):
		response.Err(w, r, http.StatusConflict, i18n.ErrRoutePrefixTaken)
	case errors.Is(err, ErrAlreadyInstalled):
		response.Err(w, r, http.StatusConflict, i18n.ErrAlreadyInstalled)
	case errors.Is(err, ErrNotInstalled), errors.Is(err, ErrNoController):
		response.Err(w, r, http.StatusConflict, i18n.ErrNotInstalled)
	case errors.Is(err, ErrConfigRejected):
		response.ErrCause(w, r, http.StatusUnprocessableEntity, i18n.ErrConfigRejected, err)
	case errors.Is(err, ErrReloadFailed):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrConfigRejected, err)
	case errors.Is(err, ErrDockerConn):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrDockerUnavailable, err)
	default:
		response.ErrCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}

// HandleStatus returns the controller status. GET /api/ingress/controller?env=
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	st, err := h.svc.Status(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress status failed", "env", envID)
		return
	}
	response.OK(w, st)
}

// HandleInstall installs the controller. POST /api/ingress/controller?env=
func (h *Handler) HandleInstall(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var req struct {
		AcmeEmail string `json:"acmeEmail"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.svc.Install(r.Context(), envID, strings.TrimSpace(req.AcmeEmail)); err != nil {
		h.fail(w, r, err, i18n.ErrInstallFailed, "ingress install failed", "env", envID)
		return
	}
	h.audit(r, "controller", "installed", controllerContainer, controllerContainer, envID, "warning")
	response.Created(w, map[string]string{"container": controllerContainer})
}

// HandleUninstall removes the controller. DELETE /api/ingress/controller?env=&purge=true
func (h *Handler) HandleUninstall(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	purge := r.URL.Query().Get("purge") == "true"
	if err := h.svc.Uninstall(r.Context(), envID, purge); err != nil {
		h.fail(w, r, err, i18n.ErrUninstallFailed, "ingress uninstall failed", "env", envID)
		return
	}
	h.audit(r, "controller", "removed", controllerContainer, controllerContainer, envID, "warning")
	response.OK(w, map[string]bool{"purged": purge})
}

// HandleReload re-applies the stored routes. POST /api/ingress/controller/reload?env=
func (h *Handler) HandleReload(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	if err := h.svc.Resync(r.Context(), envID); err != nil {
		h.fail(w, r, err, i18n.ErrApplyFailed, "ingress reload failed", "env", envID)
		return
	}
	h.audit(r, "controller", "reloaded", controllerContainer, controllerContainer, envID, "info")
	response.OK(w, map[string]bool{"reloaded": true})
}

// HandleRouteList lists routes with certificate expiry. GET /api/ingress/routes?env=
func (h *Handler) HandleRouteList(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	routes, err := h.svc.Routes(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress route list failed", "env", envID)
		return
	}
	response.OK(w, routes)
}

// HandleRouteCreate creates a route. POST /api/ingress/routes?env=
func (h *Handler) HandleRouteCreate(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in RouteInput
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	route, err := h.svc.CreateRoute(r.Context(), envID, in)
	if err != nil {
		h.fail(w, r, err, i18n.ErrSaveFailed, "ingress route create failed", "env", envID, "host", in.Host)
		return
	}
	h.audit(r, "route", "created", route.ID, route.Host+route.PathPrefix, envID, "info")
	response.Created(w, route)
}

// HandleRouteUpdate updates a route. PUT /api/ingress/routes/{id}?env=
func (h *Handler) HandleRouteUpdate(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in RouteInput
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	id := chi.URLParam(r, "id")
	route, err := h.svc.UpdateRoute(r.Context(), envID, id, in)
	if err != nil {
		h.fail(w, r, err, i18n.ErrSaveFailed, "ingress route update failed", "env", envID, "id", id)
		return
	}
	h.audit(r, "route", "updated", route.ID, route.Host+route.PathPrefix, envID, "info")
	response.OK(w, route)
}

// HandleRouteDelete deletes a route. DELETE /api/ingress/routes/{id}?env=
func (h *Handler) HandleRouteDelete(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	route, err := h.svc.DeleteRoute(r.Context(), envID, id)
	if err != nil {
		h.fail(w, r, err, i18n.ErrDeleteFailed, "ingress route delete failed", "env", envID, "id", id)
		return
	}
	h.audit(r, "route", "deleted", route.ID, route.Host+route.PathPrefix, envID, "warning")
	response.OK(w, map[string]string{"id": id})
}

// HandleCertList lists certificate expiry per hostname. GET /api/ingress/certificates?env=
func (h *Handler) HandleCertList(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	certs, err := h.svc.Certs(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress cert list failed", "env", envID)
		return
	}
	response.OK(w, certs)
}
