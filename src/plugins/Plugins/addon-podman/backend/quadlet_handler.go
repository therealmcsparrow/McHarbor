// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/response"
)

// agentFailure maps the agent states an operator fixes outside this page (update the agent,
// enable the socket, use a native agent) and a unit the agent refused, with no log line.
func agentFailure(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, ErrAgentNoSocket):
		return i18n.ErrAgentNoSocket, http.StatusConflict, true
	case errors.Is(err, ErrAgentOutdated):
		return i18n.ErrAgentOutdated, http.StatusConflict, true
	case errors.Is(err, ErrAgentOffline):
		return i18n.ErrAgentOffline, http.StatusConflict, true
	case errors.Is(err, ErrQuadletsUnsupported):
		return i18n.ErrQuadletsUnsupported, http.StatusConflict, true
	case errors.Is(err, ErrInvalidQuadlet):
		return i18n.ErrInvalidQuadlet, http.StatusBadRequest, true
	}
	return "", 0, false
}

// quadletBody is the PUT body: the unit file's whole text.
type quadletBody struct {
	Content string `json:"content"`
}

// HandleListQuadlets lists the agent host's quadlet unit files.
func (h *Handler) HandleListQuadlets(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Quadlets(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return
	}
	response.OK(w, list)
}

// HandleReadQuadlet returns one unit file's text. It is gated on podman.quadlets.manage,
// not view, and audited at warning, because a unit's Environment lines may carry secrets.
func (h *Handler) HandleReadQuadlet(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	name := chi.URLParam(r, "name")
	content, err := h.svc.QuadletContent(r.Context(), envID, name)
	if err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return
	}
	h.audit(r, "quadlet", "read", name, envID, "warning")
	response.OK(w, map[string]string{"name": name, "content": content})
}

// HandleWriteQuadlet creates or replaces a unit file after the host-access guard, then
// reloads systemd so the generator makes its service.
func (h *Handler) HandleWriteQuadlet(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	name := chi.URLParam(r, "name")
	if !validQuadletName(name) {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidQuadletName)
		return
	}
	if reservedQuadletName(name) {
		response.Refuse(w, r, http.StatusBadRequest, i18n.ErrQuadletReservedName, quadletUnitService(name), nil)
		return
	}
	var body quadletBody
	// The limit sits above the content cap so an oversized unit is refused as such.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxQuadletContent)).Decode(&body); err != nil {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidBody)
		return
	}
	hostSelf, ok := h.guardQuadletHostAccess(w, r, envID, name, body.Content)
	if !ok {
		return
	}
	err := h.svc.WriteQuadlet(r.Context(), envID, name, body.Content, hostSelf)
	if errors.Is(err, ErrQuadletShadowsUnit) {
		h.audit(r, "quadlet", "refused", name, envID, "warning")
		service := quadletUnitService(name)
		response.Refuse(w, r, http.StatusForbidden, i18n.ErrQuadletShadowsUnit, service,
			hostAccessDenied{Permission: permHostSelf, Target: "host_unit", Reasons: []string{service}})
		return
	}
	if err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return
	}
	h.audit(r, "quadlet", "written", name, envID, "warning")
	response.OK(w, map[string]string{"name": name})
}

// guardQuadletHostAccess refuses a unit that reaches the host to a caller without the global
// host_self.manage, the same rule a kube play follows. It reports whether the caller holds
// that key, which the agent's shadow check needs, and whether the write may go on. A
// dependency lists the directory and a Pod= reads the pod first; a failed call stops the write.
func (h *Handler) guardQuadletHostAccess(w http.ResponseWriter, r *http.Request, envID, name, content string) (hostSelf, ok bool) {
	fields, err := quadletHostAccessIn(name, content, quadletLookup{
		siblings: func() ([]string, error) { return h.svc.QuadletNames(r.Context(), envID) },
		unit:     func(n string) (string, error) { return h.svc.QuadletContent(r.Context(), envID, n) },
	})
	switch {
	case errors.Is(err, ErrQuadletPodUnusable):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrQuadletPodUnusable, err)
		return false, false
	case errors.Is(err, ErrInvalidQuadlet):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidQuadlet, err)
		return false, false
	case err != nil:
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return false, false
	}
	allowed, err := h.holds(r, "", permHostSelf)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("podman: host_self.manage check failed", "env", envID, "error", err)
		}
		response.ErrCause(w, r, http.StatusInternalServerError, i18n.ErrPermissionCheck, err)
		return false, false
	}
	if allowed || len(fields) == 0 {
		return allowed, true
	}
	h.audit(r, "quadlet", "refused", name, envID, "warning")
	named := fields
	if len(named) > maxNamedFields {
		named = named[:maxNamedFields]
	}
	response.Refuse(w, r, http.StatusForbidden, i18n.ErrQuadletHostAccess, strings.Join(named, ", "),
		hostAccessDenied{Permission: permHostSelf, Target: "host_access", Reasons: named})
	return false, false
}

// HandleRemoveQuadlet stops the unit's service, removes the file and reloads systemd.
func (h *Handler) HandleRemoveQuadlet(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	name := chi.URLParam(r, "name")
	stopErr, err := h.svc.RemoveQuadlet(r.Context(), envID, name)
	if stopErr != nil && h.logger != nil {
		h.logger.Warn("podman: stopping a quadlet before removal failed", "env", envID, "name", name, "error", stopErr)
	}
	if err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return
	}
	h.audit(r, "quadlet", "removed", name, envID, "warning")
	response.OK(w, map[string]string{"name": name})
}

// HandleQuadletAction starts or stops the unit's service.
func (h *Handler) HandleQuadletAction(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	name, action := chi.URLParam(r, "name"), chi.URLParam(r, "action")
	if err := h.svc.QuadletAction(r.Context(), envID, name, action); err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return
	}
	severity := "info"
	if action == "stop" {
		severity = "warning"
	}
	h.audit(r, "quadlet", action, name, envID, severity)
	response.OK(w, map[string]string{"name": name, "action": action})
}
