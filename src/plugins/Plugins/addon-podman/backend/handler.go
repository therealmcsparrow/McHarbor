// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/response"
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

// Handler serves the plugin's routes. It exists before Init because the loader
// captures its method values when routes register; attach wires it afterwards.
type Handler struct {
	svc    *Service
	logger pluginLogger
	audits auditSink
	perms  rbacChecker
	// roots is the data root the host last announced per environment.
	roots dataRootCache
}

func (h *Handler) attach(svc *Service, logger pluginLogger, audits auditSink, perms rbacChecker) {
	h.svc, h.logger, h.audits, h.perms = svc, logger, audits, perms
}

// holds asks the host whether the caller holds perm on envID ("" asks for a global
// grant). No RBAC handle, or no user, is a no: every caller fails closed.
func (h *Handler) holds(r *http.Request, envID, perm string) (bool, error) {
	u := auth.RequireAuth(r)
	if h.perms == nil || u == nil {
		return false, nil
	}
	allowed, err := h.perms.HasPermission(u.ID, envID, perm)
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", perm, err)
	}
	return allowed, nil
}

// hostAccessDenied is the refusal body, in the shape of the host's own host_self denial.
type hostAccessDenied struct {
	Permission string   `json:"permission"`
	Target     string   `json:"target"`
	Reasons    []string `json:"reasons"`
}

// guardHostAccess refuses a play whose YAML reaches the host to a caller without the
// global host_self.manage, and reports whether the play may go ahead. The host asks the
// same only on its own environment; the plugin cannot tell which one that is, so it asks
// on every environment.
func (h *Handler) guardHostAccess(w http.ResponseWriter, r *http.Request, envID string, req KubeRequest) bool {
	if !validKubeYAML(req.YAML) {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidYAML)
		return false
	}
	fields, err := kubeHostAccess(req.YAML)
	if err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrYAMLUnparsable, err)
		return false
	}
	if len(fields) == 0 {
		return true
	}
	allowed, err := h.holds(r, "", permHostSelf)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("podman: host_self.manage check failed", "env", envID, "error", err)
		}
		response.ErrCause(w, r, http.StatusInternalServerError, i18n.ErrPermissionCheck, err)
		return false
	}
	if allowed {
		return true
	}
	h.audit(r, "kube", "refused", "", envID, "warning")
	named := fields
	if len(named) > maxNamedFields {
		named = named[:maxNamedFields]
	}
	response.Refuse(w, r, http.StatusForbidden, i18n.ErrHostAccessRequired, strings.Join(named, ", "),
		hostAccessDenied{Permission: permHostSelf, Target: "host_access", Reasons: named})
	return false
}

// audit records the entity a mutation touched; the host's fallback row carries
// only the path, and a pod is better found by name and environment.
func (h *Handler) audit(r *http.Request, entity, action, ref, envID, severity string) {
	h.auditWith(r, entity, action, ref, envID, severity, nil)
}

// auditWith is audit with extra fields, such as the two folders of a data-root repoint.
func (h *Handler) auditWith(r *http.Request, entity, action, ref, envID, severity string, extra map[string]any) {
	if h.audits == nil {
		return
	}
	fields := map[string]any{
		"entity_type": entity, "entity_id": ref, "entity_name": ref,
		"environment_id": envID, "severity": severity,
	}
	for k, v := range extra {
		fields[k] = v
	}
	if u := auth.RequireAuth(r); u != nil {
		fields["user_id"], fields["username"] = u.ID, u.Username
	}
	if err := h.audits.Emit("plugin.podman."+entity+"."+action, fields); err != nil && h.logger != nil {
		h.logger.Error("podman: audit emit failed", "error", err)
	}
}

// guard authenticates and reads ?env=, writing the refusal itself.
func (h *Handler) guard(w http.ResponseWriter, r *http.Request) (string, bool) {
	if auth.RequireAuth(r) == nil {
		response.Err(w, r, http.StatusUnauthorized, i18n.ErrUnauthorized)
		return "", false
	}
	envID := r.URL.Query().Get("env")
	if envID == "" {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrNoEnvironment)
		return "", false
	}
	return envID, true
}

// refusalCode names the environment states an operator fixes by choosing
// another environment, as opposed to failures worth a log line.
func refusalCode(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrNotPodman):
		return string(i18n.ErrNotPodman), true
	case errors.Is(err, ErrAgentTransport):
		return string(i18n.ErrAgentUnsupported), true
	case errors.Is(err, ErrTransportUnsupported):
		return string(i18n.ErrTransportUnsupported), true
	case errors.Is(err, ErrAgentNoSocket):
		return string(i18n.ErrAgentNoSocket), true
	case errors.Is(err, ErrAgentOutdated):
		return string(i18n.ErrAgentOutdated), true
	case errors.Is(err, ErrAgentOffline):
		return string(i18n.ErrAgentOffline), true
	}
	return "", false
}

// fail maps a service error to a status and code; the real error is logged
// and, redacted, returned as the cause.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode, envID string) {
	var le *LibpodError
	switch {
	case errors.Is(err, ErrInvalidPod):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidPod)
		return
	case errors.Is(err, ErrInvalidAction):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidAction)
		return
	case errors.Is(err, ErrInvalidYAML):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidYAML)
		return
	case errors.Is(err, ErrNotPodman):
		response.Err(w, r, http.StatusConflict, i18n.ErrNotPodman)
		return
	case errors.Is(err, ErrAgentTransport):
		response.Err(w, r, http.StatusConflict, i18n.ErrAgentUnsupported)
		return
	case errors.Is(err, ErrTransportUnsupported):
		response.Err(w, r, http.StatusConflict, i18n.ErrTransportUnsupported)
		return
	case errors.Is(err, ErrInvalidQuadletName):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidQuadletName)
		return
	case errors.Is(err, ErrQuadletsNeedAgent):
		response.Err(w, r, http.StatusConflict, i18n.ErrQuadletsNeedAgent)
		return
	}
	if code, status, ok := agentFailure(err); ok {
		response.ErrCause(w, r, status, code, err)
		return
	}
	if h.logger != nil {
		h.logger.Error("podman: request failed", "env", envID, "path", r.URL.Path, "error", err)
	}
	switch {
	case errors.Is(err, ErrQuadletNotFound):
		response.ErrCause(w, r, http.StatusNotFound, i18n.ErrQuadletNotFound, err)
	case errors.Is(err, ErrQuadletFailed):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrQuadletFailed, err)
	case errors.Is(err, ErrAgentRefused):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrAgentRefused, err)
	case errors.Is(err, ErrPodNotFound):
		response.ErrCause(w, r, http.StatusNotFound, i18n.ErrPodNotFound, err)
	case errors.Is(err, ErrUnreachable), errors.Is(err, ErrNoPool):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrUnreachable, err)
	case errors.As(err, &le):
		response.ErrCause(w, r, http.StatusBadGateway, fallback, err)
	default:
		response.ErrCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}

// HandleStatus answers whether the selected environment is a Podman one.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	st, err := h.svc.Status(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrUnreachable, envID)
		return
	}
	response.OK(w, st)
}

// HandleListPods lists the environment's pods.
func (h *Handler) HandleListPods(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	pods, err := h.svc.Pods(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, envID)
		return
	}
	response.OK(w, pods)
}

// HandleInspectPod returns one pod with its containers.
func (h *Handler) HandleInspectPod(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	pod, err := h.svc.Pod(r.Context(), envID, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, envID)
		return
	}
	response.OK(w, pod)
}

// HandlePodAction runs start, stop, restart, pause, unpause or kill.
func (h *Handler) HandlePodAction(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	ref, action := chi.URLParam(r, "id"), chi.URLParam(r, "action")
	if err := h.svc.PodAction(r.Context(), envID, ref, action); err != nil {
		h.fail(w, r, err, i18n.ErrActionFailed, envID)
		return
	}
	h.audit(r, "pod", action, ref, envID, "info")
	response.OK(w, map[string]string{"id": ref, "action": action})
}

// HandleRemovePod deletes a pod; ?force=true also removes running containers.
func (h *Handler) HandleRemovePod(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	ref := chi.URLParam(r, "id")
	if err := h.svc.RemovePod(r.Context(), envID, ref, r.URL.Query().Get("force") == "true"); err != nil {
		h.fail(w, r, err, i18n.ErrRemoveFailed, envID)
		return
	}
	h.audit(r, "pod", "removed", ref, envID, "warning")
	response.OK(w, map[string]string{"id": ref})
}

// HandleGenerateKube returns Kubernetes YAML for a pod.
func (h *Handler) HandleGenerateKube(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	y, err := h.svc.GenerateKube(r.Context(), envID, chi.URLParam(r, "name"))
	if err != nil {
		h.fail(w, r, err, i18n.ErrGenerateFailed, envID)
		return
	}
	reveal, err := h.holds(r, envID, permRevealEnv)
	if err != nil && h.logger != nil {
		// A failed check withholds the values; the YAML is still worth returning.
		h.logger.Error("podman: containers.manage check failed", "env", envID, "error", err)
	}
	if !reveal {
		if y, err = redactKube(y); err != nil {
			h.fail(w, r, err, i18n.ErrGenerateFailed, envID)
			return
		}
	}
	response.OK(w, map[string]any{"yaml": y, "redacted": !reveal})
}

// HandlePlayKube creates workloads from Kubernetes YAML.
func (h *Handler) HandlePlayKube(w http.ResponseWriter, r *http.Request) {
	h.kube(w, r, "played", h.guardHostAccess, func(env string, req KubeRequest) (*KubeReport, error) {
		return h.svc.PlayKube(r.Context(), env, req)
	})
}

// HandleDownKube removes the workloads the same YAML created.
func (h *Handler) HandleDownKube(w http.ResponseWriter, r *http.Request) {
	h.kube(w, r, "torn_down", nil, func(env string, req KubeRequest) (*KubeReport, error) {
		return h.svc.DownKube(r.Context(), env, req)
	})
}

// kubeGuard vets a decoded kube body before it is sent, writing any refusal itself.
type kubeGuard func(w http.ResponseWriter, r *http.Request, envID string, req KubeRequest) bool

func (h *Handler) kube(w http.ResponseWriter, r *http.Request, action string, guard kubeGuard, run func(string, KubeRequest) (*KubeReport, error)) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var req KubeRequest
	// The body limit sits above maxKubeYAML so an oversized document is refused
	// as such, not as an unreadable body.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxKubeYAML)).Decode(&req); err != nil {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidBody)
		return
	}
	if guard != nil && !guard(w, r, envID, req) {
		return
	}
	rep, err := run(envID, req)
	if err != nil {
		h.fail(w, r, err, i18n.ErrKubeFailed, envID)
		return
	}
	h.audit(r, "kube", action, "", envID, "warning")
	response.OK(w, rep)
}
