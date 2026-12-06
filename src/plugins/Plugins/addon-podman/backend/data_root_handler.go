// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/response"
)

// maxDataRootBody caps a step body: a ref, the workload's paths and two prefixes.
const maxDataRootBody = 256 << 10

// dataRootStep is the body of stop, start and repoint.
type dataRootStep struct {
	Ref       string `json:"ref"`
	OldPrefix string `json:"oldPrefix,omitempty"`
	NewPrefix string `json:"newPrefix,omitempty"`
}

// permissionRefusal names the key a refused caller lacks, the shape the host's refusals use.
type permissionRefusal struct {
	Permission string `json:"permission"`
}

// dataRootGuard authenticates, reads ?env= and requires the global data_root.move. The host
// calls these routes as the move's requester, who holds it; anyone else calling them directly
// is refused, so the routes are never a side door around the move's own gates.
func (h *Handler) dataRootGuard(w http.ResponseWriter, r *http.Request) (string, bool) {
	envID, ok := h.guard(w, r)
	if !ok {
		return "", false
	}
	return envID, h.require(w, r, envID, "", permDataRootMove)
}

// require refuses a caller without perm on scope ("" = global), writing the refusal itself.
func (h *Handler) require(w http.ResponseWriter, r *http.Request, envID, scope, perm string) bool {
	allowed, err := h.holds(r, scope, perm)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("podman: permission check failed", "env", envID, "permission", perm, "error", err)
		}
		response.ErrCause(w, r, http.StatusInternalServerError, i18n.ErrPermissionCheck, err)
		return false
	}
	if !allowed {
		response.Refuse(w, r, http.StatusForbidden, i18n.ErrDataRootForbidden, perm, permissionRefusal{Permission: perm})
	}
	return allowed
}

// dataRootRef parses a ref and, for a quadlet, requires podman.quadlets.manage on the
// environment, the key every other quadlet start, stop and write asks for.
func (h *Handler) dataRootRef(w http.ResponseWriter, r *http.Request, envID, ref string) (string, string, bool) {
	kind, name, err := parseDataRootRef(ref)
	if err != nil {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrDataRootRefInvalid)
		return "", "", false
	}
	if kind == "quadlet" && !h.require(w, r, envID, envID, permQuadletsManage) {
		return "", "", false
	}
	return kind, name, true
}

func (h *Handler) decodeStep(w http.ResponseWriter, r *http.Request) (dataRootStep, bool) {
	var step dataRootStep
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDataRootBody)).Decode(&step); err != nil {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidBody)
		return step, false
	}
	return step, true
}

// dataRootFail maps the participant's own errors, then falls back to the plugin's mapping.
func (h *Handler) dataRootFail(w http.ResponseWriter, r *http.Request, err error, envID string) {
	switch {
	case errors.Is(err, ErrDataRootStopTimeout):
		response.ErrCause(w, r, http.StatusGatewayTimeout, i18n.ErrDataRootStopTimeout, err)
	case errors.Is(err, ErrDataRootUnsupported):
		response.ErrCause(w, r, http.StatusConflict, i18n.ErrDataRootUnsupported, err)
	default:
		h.fail(w, r, err, i18n.ErrDataRootFailed, envID)
	}
}

// HandleDataRootList lists the pods and quadlets with a folder under ?root=, or under the
// root the host last announced for the environment when the caller names none.
func (h *Handler) HandleDataRootList(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.dataRootGuard(w, r)
	if !ok {
		return
	}
	root := r.URL.Query().Get("root")
	if root == "" {
		root = h.roots.get(envID)
	}
	root = cleanDataRootPrefix(root)
	if root == "" {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrDataRootPrefixInvalid)
		return
	}
	list, err := h.svc.DataRootWorkloads(r.Context(), envID, root)
	if err != nil {
		h.dataRootFail(w, r, err, envID)
		return
	}
	response.OK(w, list)
}

// HandleDataRootStop stops a workload so its data is quiescent before the copy.
func (h *Handler) HandleDataRootStop(w http.ResponseWriter, r *http.Request) {
	h.dataRootLifecycle(w, r, "stopped", h.svc.DataRootStop)
}

// HandleDataRootStart starts a workload again after the switch or a rollback.
func (h *Handler) HandleDataRootStart(w http.ResponseWriter, r *http.Request) {
	h.dataRootLifecycle(w, r, "started", h.svc.DataRootStart)
}

func (h *Handler) dataRootLifecycle(w http.ResponseWriter, r *http.Request, action string, run func(ctx context.Context, envID, kind, name string) error) {
	envID, ok := h.dataRootGuard(w, r)
	if !ok {
		return
	}
	step, ok := h.decodeStep(w, r)
	if !ok {
		return
	}
	kind, name, ok := h.dataRootRef(w, r, envID, step.Ref)
	if !ok {
		return
	}
	if err := run(r.Context(), envID, kind, name); err != nil {
		h.dataRootFail(w, r, err, envID)
		return
	}
	h.auditWith(r, "data_root", action, step.Ref, envID, "info", nil)
	response.OK(w, map[string]string{"ref": step.Ref})
}

// HandleDataRootRepoint moves every host folder of a workload from oldPrefix to newPrefix. It
// goes through the same host-access guard the kube play and the quadlet editor use, so a
// caller without the global host_self.manage cannot write a host path here either.
func (h *Handler) HandleDataRootRepoint(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.dataRootGuard(w, r)
	if !ok {
		return
	}
	step, ok := h.decodeStep(w, r)
	if !ok {
		return
	}
	oldPrefix, newPrefix := cleanDataRootPrefix(step.OldPrefix), cleanDataRootPrefix(step.NewPrefix)
	if oldPrefix == "" || newPrefix == "" || underPrefix(newPrefix, oldPrefix) || underPrefix(oldPrefix, newPrefix) {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrDataRootPrefixInvalid)
		return
	}
	kind, name, ok := h.dataRootRef(w, r, envID, step.Ref)
	if !ok {
		return
	}
	var changed bool
	if kind == "pod" {
		changed, ok = h.repointPod(w, r, envID, name, oldPrefix, newPrefix)
	} else {
		changed, ok = h.repointQuadlet(w, r, envID, name, oldPrefix, newPrefix)
	}
	if !ok {
		return
	}
	if changed {
		h.auditWith(r, "data_root", "repointed", step.Ref, envID, "warning",
			map[string]any{"old_prefix": oldPrefix, "new_prefix": newPrefix})
	}
	response.OK(w, map[string]any{"ref": step.Ref, "changed": changed})
}

// repointPod replays the pod from the YAML it was created from, with the host paths moved. Nothing
// is sent when no host path lies under oldPrefix, so a repeated step is a no-op.
func (h *Handler) repointPod(w http.ResponseWriter, r *http.Request, envID, name, oldPrefix, newPrefix string) (bool, bool) {
	podID, err := h.svc.podIDOf(r.Context(), envID, name)
	if err != nil {
		h.fail(w, r, err, i18n.ErrDataRootFailed, envID)
		return false, false
	}
	text, known, err := h.svc.podSpec(r.Context(), envID, name, podID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrDataRootFailed, envID)
		return false, false
	}
	if !known {
		response.Err(w, r, http.StatusConflict, i18n.ErrDataRootPodSpecUnknown)
		return false, false
	}
	next, changed, err := repointKube(text, oldPrefix, newPrefix)
	if err != nil {
		response.ErrCause(w, r, http.StatusConflict, i18n.ErrDataRootUnsupported, err)
		return false, false
	}
	if !changed {
		return false, true
	}
	if !h.guardHostAccess(w, r, envID, KubeRequest{YAML: next}) {
		return false, false
	}
	rep, err := h.svc.ReplayKube(r.Context(), envID, next)
	if err == nil && len(rep.Errors) > 0 {
		err = errors.New("podman: replaying the pod: " + rep.Errors[0])
	}
	if err != nil {
		h.fail(w, r, err, i18n.ErrKubeFailed, envID)
		return false, false
	}
	return true, true
}

// repointQuadlet rewrites the unit's sources and saves it the way the editor does.
func (h *Handler) repointQuadlet(w http.ResponseWriter, r *http.Request, envID, name, oldPrefix, newPrefix string) (bool, bool) {
	content, err := h.svc.QuadletContent(r.Context(), envID, name)
	if err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return false, false
	}
	next, changed, err := repointQuadlet(name, content, oldPrefix, newPrefix)
	if err != nil {
		h.dataRootFail(w, r, err, envID)
		return false, false
	}
	if !changed {
		return false, true
	}
	hostSelf, ok := h.guardQuadletHostAccess(w, r, envID, name, next)
	if !ok {
		return false, false
	}
	if err := h.svc.WriteQuadlet(r.Context(), envID, name, next, hostSelf); err != nil {
		h.fail(w, r, err, i18n.ErrQuadletFailed, envID)
		return false, false
	}
	return true, true
}

// HandleDataRootHealth samples one workload for the move's health window.
func (h *Handler) HandleDataRootHealth(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.dataRootGuard(w, r)
	if !ok {
		return
	}
	kind, name, ok := h.dataRootRef(w, r, envID, r.URL.Query().Get("ref"))
	if !ok {
		return
	}
	healthy, err := h.svc.DataRootHealthy(r.Context(), envID, kind, name)
	if err != nil {
		h.dataRootFail(w, r, err, envID)
		return
	}
	response.OK(w, map[string]bool{"healthy": healthy})
}
