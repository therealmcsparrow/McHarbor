// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// WAFSettingsRequest is the body of PUT /api/ingress/waf.
type WAFSettingsRequest struct {
	ParanoiaLevel       int `json:"paranoiaLevel"`
	InboundThreshold    int `json:"inboundThreshold"`
	RequestBodyLimitMiB int `json:"requestBodyLimitMiB"`
}

// permChecker is the host RBAC handle, narrowed to the one check the firewall routes make themselves.
type permChecker interface {
	HasPermission(userID, envID, perm string) (bool, error)
}

// mayRecreateController reports whether the caller also holds ingress.manage on the environment, which
// recreating the controller needs; without an RBAC handle it says no.
func (h *Handler) mayRecreateController(r *http.Request, envID string) bool {
	u := auth.RequireAuth(r)
	if h.rbac == nil || u == nil {
		return false
	}
	ok, err := h.rbac.HasPermission(u.ID, envID, "ingress.manage")
	if err != nil {
		h.log("ingress: permission check failed", "env", envID, "error", err)
		return false
	}
	return ok
}

// WAFModeRequest is the body of PUT /api/ingress/routes/{id}/waf. Confirm acknowledges that the first
// enable on an environment recreates the proxy on the firewall image.
type WAFModeRequest struct {
	Mode    string `json:"mode"`
	Confirm bool   `json:"confirm"`
}

// WAFExclusionRequest is the body of POST /api/ingress/routes/{id}/waf/exclusions.
type WAFExclusionRequest struct {
	Kind       string `json:"kind"`
	RuleID     int    `json:"ruleId"`
	TargetKind string `json:"targetKind"`
	TargetName string `json:"targetName"`
	Note       string `json:"note"`
}

// wafFail maps the firewall sentinels onto codes and leaves the rest to fail.
func (h *Handler) wafFail(w http.ResponseWriter, r *http.Request, err error, msg string, args ...any) {
	switch {
	case errors.Is(err, ErrInvalidWAFMode):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidWAFMode)
	case errors.Is(err, ErrInvalidWAFSettings):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidWAFSettings)
	case errors.Is(err, ErrInvalidExclusion):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidExclusion)
	case errors.Is(err, ErrExclusionNotFound):
		response.Err(w, r, http.StatusNotFound, i18n.ErrExclusionNotFound)
	case errors.Is(err, ErrTooManyExclusions):
		response.Err(w, r, http.StatusConflict, i18n.ErrTooManyExclusions)
	case errors.Is(err, ErrWAFImageUnpinned):
		response.Err(w, r, http.StatusConflict, i18n.ErrWAFImageUnpinned)
	case errors.Is(err, ErrWAFSwitchUnconfirmed):
		response.Err(w, r, http.StatusConflict, i18n.ErrWAFSwitchUnconfirmed)
	case errors.Is(err, ErrUpgradeFailed):
		h.log(msg, append(args, "error", err)...)
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrUpgradeFailed, err)
	default:
		h.fail(w, r, err, i18n.ErrWAFSaveFailed, msg, args...)
	}
}

func userName(r *http.Request) string {
	if u := auth.RequireAuth(r); u != nil {
		return u.Username
	}
	return ""
}

// HandleWAF returns settings and per-route modes. GET /api/ingress/waf?env=
func (h *Handler) HandleWAF(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	out, err := h.svc.WAF(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress firewall read failed", "env", envID)
		return
	}
	response.OK(w, out)
}

// HandleWAFSettings sets the paranoia level and threshold. PUT /api/ingress/waf?env=
func (h *Handler) HandleWAFSettings(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in WAFSettingsRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	prev, out, err := h.svc.SetWAFSettings(r.Context(), envID, WAFSettings{
		ParanoiaLevel: in.ParanoiaLevel, InboundThreshold: in.InboundThreshold, RequestBodyLimitMiB: in.RequestBodyLimitMiB,
	}, userName(r))
	if err != nil {
		h.wafFail(w, r, err, "ingress firewall settings failed", "env", envID)
		return
	}
	severity := "info"
	if out.loosens(prev) {
		severity = "warning"
	}
	h.audit(r, "waf", "settings_changed", envID, fmt.Sprintf("paranoia %d -> %d, threshold %d -> %d, body limit %d -> %d MiB",
		prev.ParanoiaLevel, out.ParanoiaLevel, prev.InboundThreshold, out.InboundThreshold,
		prev.RequestBodyLimitMiB, out.RequestBodyLimitMiB), envID, severity)
	response.OK(w, out)
}

// HandleRouteWAFMode sets one route's mode. PUT /api/ingress/routes/{id}/waf?env=
func (h *Handler) HandleRouteWAFMode(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in WAFModeRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	mode, err := ParseWAFMode(strings.TrimSpace(in.Mode))
	if err != nil {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidWAFMode)
		return
	}
	id := chi.URLParam(r, "id")
	switching, err := h.svc.SwitchRequired(r.Context(), envID, mode)
	if err != nil {
		h.wafFail(w, r, err, "ingress firewall mode failed", "env", envID, "id", id)
		return
	}
	// The first enable recreates the controller, which the upgrade route gates with ingress.manage.
	if switching && in.Confirm && !h.mayRecreateController(r, envID) {
		response.Err(w, r, http.StatusForbidden, i18n.ErrWAFSwitchNeedsManage)
		return
	}
	res, err := h.svc.SetRouteWAFMode(r.Context(), envID, id, mode, in.Confirm, userName(r))
	if err != nil {
		h.wafFail(w, r, err, "ingress firewall mode failed", "env", envID, "id", id)
		return
	}
	if res.Switched && res.Upgrade != nil {
		h.audit(r, "controller", "upgraded", envID, res.Upgrade.To, envID, "warning")
	}
	if res.Previous != mode {
		severity := "info"
		if mode.rank() < res.Previous.rank() {
			severity = "warning"
		}
		name := fmt.Sprintf("%s%s: %s -> %s", res.Route.Host, res.Route.PathPrefix, res.Previous, mode)
		h.audit(r, "waf", "mode_changed", id, name, envID, severity)
	}
	response.OK(w, res)
}

// HandleWAFExclusionAdd adds an exclusion. POST /api/ingress/routes/{id}/waf/exclusions?env=
func (h *Handler) HandleWAFExclusionAdd(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in WAFExclusionRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	id := chi.URLParam(r, "id")
	ex, err := h.svc.AddExclusion(r.Context(), envID, id, WAFExclusion{
		Kind: in.Kind, RuleID: in.RuleID, TargetKind: in.TargetKind, TargetName: in.TargetName, Note: in.Note,
	}, userName(r))
	if err != nil {
		h.wafFail(w, r, err, "ingress firewall exclusion add failed", "env", envID, "id", id)
		return
	}
	h.audit(r, "waf", "exclusion_added", ex.ID, exclusionLabel(ex), envID, "warning")
	response.Created(w, ex)
}

// HandleWAFExclusionRemove removes an exclusion. DELETE /api/ingress/routes/{id}/waf/exclusions/{exId}?env=
func (h *Handler) HandleWAFExclusionRemove(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id, exID := chi.URLParam(r, "id"), chi.URLParam(r, "exId")
	ex, err := h.svc.RemoveExclusion(r.Context(), envID, id, exID)
	if err != nil {
		h.wafFail(w, r, err, "ingress firewall exclusion remove failed", "env", envID, "id", id)
		return
	}
	h.audit(r, "waf", "exclusion_removed", ex.ID, exclusionLabel(ex), envID, "warning")
	response.OK(w, map[string]string{"id": exID})
}

// HandleWAFEvents lists events. GET /api/ingress/waf/events?env=&route=&since=
func (h *Handler) HandleWAFEvents(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var since time.Time
	if raw := r.URL.Query().Get("since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidSince)
			return
		}
		since = t
	}
	events, err := h.svc.WAFEvents(r.Context(), envID, r.URL.Query().Get("route"), since)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress firewall events failed", "env", envID)
		return
	}
	response.OK(w, events)
}

// exclusionLabel names an exclusion in the audit log; the note is the operator's and stays out.
func exclusionLabel(e WAFExclusion) string {
	if e.Kind == "target" {
		return fmt.Sprintf("rule %d, %s %s on route %s", e.RuleID, e.TargetKind, e.TargetName, e.RouteID)
	}
	return fmt.Sprintf("rule %d on route %s", e.RuleID, e.RouteID)
}
