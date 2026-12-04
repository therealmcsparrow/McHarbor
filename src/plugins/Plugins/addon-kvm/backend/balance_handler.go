// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Response codes and permission keys of the balancing routes.
const (
	codeBalanceInvalid       = "err.vm.balance_invalid"
	codeBalanceRecommendOnly = "err.vm.balance_recommend_only"
	codeBalanceBusy          = "err.vm.balance_busy"
	codeBalanceForbidden     = "err.vm.balance_forbidden"

	permViewVM = "vm.view"
)

// respondBalanceErr maps the balancing sentinels, and leaves everything else to respondErr.
func (h *Handler) respondBalanceErr(w http.ResponseWriter, r *http.Request, operation string, err error) {
	switch {
	case errors.Is(err, ErrInvalidCron), errors.Is(err, ErrBalanceInvalid):
		failErr(w, r, http.StatusBadRequest, codeBalanceInvalid, err)
	case errors.Is(err, ErrBalanceRecommendOnly):
		failErr(w, r, http.StatusConflict, codeBalanceRecommendOnly, err)
	case errors.Is(err, ErrBalanceBusy):
		failErr(w, r, http.StatusConflict, codeBalanceBusy, err)
	default:
		h.respondErr(w, r, operation, err)
	}
}

// groupFor loads the group in the URL and checks the caller holds perm on every host in it.
func (h *Handler) groupFor(w http.ResponseWriter, r *http.Request, operation, perm string) (BalanceGroup, string, bool) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return BalanceGroup{}, "", false
	}
	g, err := h.svc.BalanceGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.respondBalanceErr(w, r, operation, err)
		return BalanceGroup{}, "", false
	}
	if !h.allowedOn(userID, perm, g.EnvironmentIDs...) {
		fail(w, r, http.StatusForbidden, codeBalanceForbidden)
		return BalanceGroup{}, "", false
	}
	return g, userID, true
}

// HandleBalanceListGroups serves GET /api/vm-balancing/groups.
func (h *Handler) HandleBalanceListGroups(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	groups, err := h.svc.ListBalanceGroups(r.Context())
	if err != nil {
		h.respondBalanceErr(w, r, "list balancing groups", err)
		return
	}
	visible := make([]BalanceGroup, 0, len(groups))
	for _, g := range groups {
		if h.allowedOn(userID, permViewVM, g.EnvironmentIDs...) {
			visible = append(visible, g)
		}
	}
	ok(w, visible)
}

// HandleBalanceGetGroup serves GET /api/vm-balancing/groups/{id}.
func (h *Handler) HandleBalanceGetGroup(w http.ResponseWriter, r *http.Request) {
	if g, _, allowed := h.groupFor(w, r, "read a balancing group", permViewVM); allowed {
		ok(w, g)
	}
}

// saveGroup is the shared body of create and update. Applying moves on its own needs the
// migrate key on every host, so a group above recommend-only asks for it when it is saved.
func (h *Handler) saveGroup(w http.ResponseWriter, r *http.Request, id, userID string) {
	var in BalanceGroupInput
	if err := decode(r, &in); err != nil {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	perm := permViewVM
	if in.Mode != "" && in.Mode != balModeRecommend {
		perm = permMigrate
	}
	if !h.allowedOn(userID, perm, uniqueStrings(in.EnvironmentIDs)...) {
		fail(w, r, http.StatusForbidden, codeBalanceForbidden)
		return
	}
	g, err := h.svc.SaveBalanceGroup(r.Context(), id, userID, in)
	if err != nil {
		h.respondBalanceErr(w, r, "save a balancing group", err)
		return
	}
	event := "plugin.kvm.balance.group_updated"
	if id == "" {
		event = "plugin.kvm.balance.group_created"
	}
	h.emit(userID, event, map[string]any{"groupId": g.ID, "name": g.Name, "mode": g.Mode, "hosts": g.EnvironmentIDs})
	if id == "" {
		created(w, g, "")
		return
	}
	ok(w, g)
}

// HandleBalanceCreateGroup serves POST /api/vm-balancing/groups.
func (h *Handler) HandleBalanceCreateGroup(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	h.saveGroup(w, r, "", userID)
}

// HandleBalanceUpdateGroup serves PUT /api/vm-balancing/groups/{id}.
func (h *Handler) HandleBalanceUpdateGroup(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := h.svc.BalanceGroup(r.Context(), id); err != nil {
		h.respondBalanceErr(w, r, "update a balancing group", err)
		return
	}
	h.saveGroup(w, r, id, userID)
}

// HandleBalanceDeleteGroup serves DELETE /api/vm-balancing/groups/{id}.
func (h *Handler) HandleBalanceDeleteGroup(w http.ResponseWriter, r *http.Request) {
	g, userID, allowed := h.groupFor(w, r, "delete a balancing group", permViewVM)
	if !allowed {
		return
	}
	if err := h.svc.DeleteBalanceGroup(r.Context(), g.ID); err != nil {
		h.respondBalanceErr(w, r, "delete a balancing group", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.group_deleted", map[string]any{"groupId": g.ID, "name": g.Name})
	okMsg(w, "")
}

// HandleBalancePlan serves GET /api/vm-balancing/groups/{id}/plan.
func (h *Handler) HandleBalancePlan(w http.ResponseWriter, r *http.Request) {
	g, _, allowed := h.groupFor(w, r, "plan balancing", permViewVM)
	if !allowed {
		return
	}
	view, err := h.svc.PlanBalance(r.Context(), g)
	if err != nil {
		h.respondBalanceErr(w, r, "plan balancing", err)
		return
	}
	ok(w, view)
}

// applyRequest is the body of POST .../apply: the moves the operator approved.
type applyRequest struct {
	Moves []ApplyMoveRef `json:"moves"`
	// All approves every move of the fresh plan, for a script that cannot show the plan to a person first.
	All bool `json:"all,omitempty"`
}

// HandleBalanceApply serves POST /api/vm-balancing/groups/{id}/apply. The key on the route is
// compute.balance.manage; migrating still needs vm.migrate on every host of the group.
func (h *Handler) HandleBalanceApply(w http.ResponseWriter, r *http.Request) {
	g, userID, allowed := h.groupFor(w, r, "apply balancing", permMigrate)
	if !allowed {
		return
	}
	var req applyRequest
	if err := decode(r, &req); err != nil || len(req.Moves) == 0 && !req.All {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	result, err := h.svc.ApplyBalance(r.Context(), g, userID, req.Moves, req.All)
	if err != nil {
		h.respondBalanceErr(w, r, "apply balancing", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.applied", map[string]any{
		"groupId": g.ID, "name": g.Name, "accepted": len(result.Accepted), "stale": len(result.Stale),
	})
	writeJSON(w, http.StatusAccepted, apiEnvelope{Success: true, Data: result})
}

// HandleBalanceListRules serves GET /api/vm-balancing/groups/{id}/rules.
func (h *Handler) HandleBalanceListRules(w http.ResponseWriter, r *http.Request) {
	g, _, allowed := h.groupFor(w, r, "list balancing rules", permViewVM)
	if !allowed {
		return
	}
	rules, err := h.svc.BalanceRules(r.Context(), g.ID)
	if err != nil {
		h.respondBalanceErr(w, r, "list balancing rules", err)
		return
	}
	ok(w, rules)
}

// HandleBalanceCreateRule serves POST /api/vm-balancing/groups/{id}/rules.
func (h *Handler) HandleBalanceCreateRule(w http.ResponseWriter, r *http.Request) {
	g, userID, allowed := h.groupFor(w, r, "create a balancing rule", permViewVM)
	if !allowed {
		return
	}
	var in BalanceRuleInput
	if err := decode(r, &in); err != nil {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	rule, err := h.svc.SaveBalanceRule(r.Context(), g.ID, "", in)
	if err != nil {
		h.respondBalanceErr(w, r, "create a balancing rule", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.rule_created", map[string]any{"groupId": g.ID, "ruleId": rule.ID, "kind": rule.Kind})
	created(w, rule, "")
}

// HandleBalanceUpdateRule serves PUT /api/vm-balancing/groups/{id}/rules/{ruleId}.
func (h *Handler) HandleBalanceUpdateRule(w http.ResponseWriter, r *http.Request) {
	g, userID, allowed := h.groupFor(w, r, "update a balancing rule", permViewVM)
	if !allowed {
		return
	}
	var in BalanceRuleInput
	if err := decode(r, &in); err != nil {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	rule, err := h.svc.SaveBalanceRule(r.Context(), g.ID, chi.URLParam(r, "ruleId"), in)
	if err != nil {
		h.respondBalanceErr(w, r, "update a balancing rule", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.rule_updated", map[string]any{"groupId": g.ID, "ruleId": rule.ID, "kind": rule.Kind})
	ok(w, rule)
}

// HandleBalanceDeleteRule serves DELETE /api/vm-balancing/groups/{id}/rules/{ruleId}.
func (h *Handler) HandleBalanceDeleteRule(w http.ResponseWriter, r *http.Request) {
	g, userID, allowed := h.groupFor(w, r, "delete a balancing rule", permViewVM)
	if !allowed {
		return
	}
	ruleID := chi.URLParam(r, "ruleId")
	if err := h.svc.DeleteBalanceRule(r.Context(), g.ID, ruleID); err != nil {
		h.respondBalanceErr(w, r, "delete a balancing rule", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.rule_deleted", map[string]any{"groupId": g.ID, "ruleId": ruleID})
	okMsg(w, "")
}

// HandleBalanceMoves serves GET /api/vm-balancing/moves, optionally for one ?group=.
func (h *Handler) HandleBalanceMoves(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	moves, err := h.svc.BalanceMoves(r.Context(), strings.TrimSpace(r.URL.Query().Get("group")))
	if err != nil {
		h.respondBalanceErr(w, r, "list balancing moves", err)
		return
	}
	visible := make([]BalanceMove, 0, len(moves))
	for _, m := range moves {
		if h.allowedOn(userID, permViewVM, m.From, m.To) {
			visible = append(visible, m)
		}
	}
	ok(w, visible)
}

// canMigrateTo answers whether userID may land a guest on a host.
func (h *Handler) canMigrateTo(userID string) func(string) bool {
	return func(env string) bool { return h.allowedOn(userID, permMigrate, env) }
}

// HandleMaintenanceDrainPlan serves GET /api/vm-balancing/maintenance-drain?env=.
func (h *Handler) HandleMaintenanceDrainPlan(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID := strings.TrimSpace(r.URL.Query().Get("env"))
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	items, err := h.svc.DrainPlan(r.Context(), envID, h.canMigrateTo(userID))
	if err != nil {
		h.respondBalanceErr(w, r, "plan a maintenance drain", err)
		return
	}
	ok(w, map[string]any{"items": items})
}

// HandleMaintenanceDrain serves POST /api/vm-balancing/maintenance-drain?env=.
func (h *Handler) HandleMaintenanceDrain(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID := strings.TrimSpace(r.URL.Query().Get("env"))
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	if !h.allowedOn(userID, permMigrate, envID) {
		fail(w, r, http.StatusForbidden, codeBalanceForbidden)
		return
	}
	result, err := h.svc.Drain(r.Context(), envID, userID, h.canMigrateTo(userID))
	if err != nil {
		h.respondBalanceErr(w, r, "drain a host for maintenance", err)
		return
	}
	h.emit(userID, "plugin.kvm.balance.maintenance_drain", map[string]any{
		"envId": envID, "moved": len(result.Moved), "failed": len(result.Failed),
	})
	ok(w, result)
}
