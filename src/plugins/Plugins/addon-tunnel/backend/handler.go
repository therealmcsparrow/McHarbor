// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-tunnel/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-tunnel/backend/internal/response"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

type auditSink interface {
	Emit(event string, fields map[string]any) error
}

// Handler serves the plugin's routes. It is created before Init so the route table captures a
// stable object; attach wires the dependencies afterwards.
type Handler struct {
	svc    *Service
	logger pluginLogger
	audits auditSink
}

func (h *Handler) attach(svc *Service, logger pluginLogger, audits auditSink) {
	h.svc, h.logger, h.audits = svc, logger, audits
}

func (h *Handler) log(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Error(msg, args...)
	}
}

// audit records one mutation as plugin.tunnel.<entity>.<action>. Secrets are never part of the fields.
func (h *Handler) audit(r *http.Request, entity, action, id, name, envID, severity string, extra ...map[string]any) {
	if h.audits == nil {
		return
	}
	fields := map[string]any{
		"entity_type": entity, "entity_id": id, "entity_name": name,
		"environment_id": envID, "severity": severity,
	}
	for _, m := range extra {
		for k, v := range m {
			fields[k] = v
		}
	}
	if u := auth.RequireAuth(r); u != nil {
		fields["user_id"], fields["username"] = u.ID, u.Username
	}
	if err := h.audits.Emit("plugin.tunnel."+entity+"."+action, fields); err != nil {
		h.log("tunnel: audit emit failed", "error", err)
	}
}

// guard authenticates and resolves the environment, writing the failure itself.
func (h *Handler) guard(w http.ResponseWriter, r *http.Request) (userID, envID string, ok bool) {
	u := auth.RequireAuth(r)
	if u == nil {
		response.Err(w, r, http.StatusUnauthorized, i18n.ErrUnauthorized)
		return "", "", false
	}
	envID = response.EnvID(r)
	if envID == "" {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrNoEnvironment)
		return "", "", false
	}
	return u.ID, envID, true
}

// fail maps a service error onto a status and i18n code; the raw error is logged.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode, msg string, args ...any) {
	h.log(msg, append(args, "error", err)...)
	var cfe *cfError
	switch {
	case errors.Is(err, ErrDottedTarget):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrTargetDotted, err)
	case errors.Is(err, ErrInvalidConfig):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidConfig, err)
	case errors.Is(err, ErrInvalidHost):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidHost, err)
	case errors.Is(err, ErrInvalidTarget):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidTarget, err)
	case errors.Is(err, ErrInvalidPort):
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidPort, err)
	case errors.Is(err, ErrTunnelNotFound):
		response.Err(w, r, http.StatusNotFound, i18n.ErrTunnelNotFound)
	case errors.Is(err, ErrExposureGone):
		response.Err(w, r, http.StatusNotFound, i18n.ErrExposureNotFound)
	case errors.Is(err, ErrTunnelExists):
		response.Err(w, r, http.StatusConflict, i18n.ErrTunnelExists)
	case errors.Is(err, ErrExposureExists):
		response.Err(w, r, http.StatusConflict, i18n.ErrExposureExists)
	case errors.Is(err, ErrForeignRule):
		response.ErrCause(w, r, http.StatusConflict, i18n.ErrForeignRule, err)
	case errors.Is(err, ErrForeignDNS):
		response.ErrCause(w, r, http.StatusConflict, i18n.ErrForeignDNS, err)
	case errors.Is(err, ErrConfirmRequired):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrConfirmFunnel)
	case errors.Is(err, ErrContainerPermission):
		response.Err(w, r, http.StatusForbidden, i18n.ErrContainerPerm)
	case errors.Is(err, ErrPortsExhausted):
		response.Err(w, r, http.StatusConflict, i18n.ErrPortsExhausted)
	case errors.Is(err, ErrNoProvider):
		response.Err(w, r, http.StatusConflict, i18n.ErrNoProvider)
	case errors.Is(err, ErrVaultUnavailable):
		response.Err(w, r, http.StatusConflict, i18n.ErrVaultUnavailable)
	case errors.Is(err, ErrVaultDenied):
		response.Err(w, r, http.StatusForbidden, i18n.ErrVaultDenied)
	case errors.Is(err, ErrVaultReveal):
		response.Err(w, r, http.StatusForbidden, i18n.ErrVaultReveal)
	case errors.Is(err, ErrVaultNotFound):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrVaultNotFound)
	case errors.As(err, &cfe):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrProviderRejected, err)
	case errors.Is(err, ErrDockerConn):
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrDockerUnavailable, err)
	default:
		response.ErrCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}

// HandleTunnelList lists tunnels. GET /api/tunnel/tunnels?env=
func (h *Handler) HandleTunnelList(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Tunnels(r.Context(), userID, envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "tunnel list failed", "env", envID)
		return
	}
	response.OK(w, list)
}

// HandleTunnelCreate creates a tunnel and starts its connector. POST /api/tunnel/tunnels?env=
func (h *Handler) HandleTunnelCreate(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in TunnelInput
	if err := response.Decode(w, r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	t, err := h.svc.CreateTunnel(r.Context(), userID, envID, in)
	if err != nil {
		h.fail(w, r, err, i18n.ErrCreateFailed, "tunnel create failed", "env", envID, "name", in.Name)
		return
	}
	h.audit(r, "tunnel", "created", t.ID, t.Name, envID, "warning", tunnelAudit(t))
	response.Created(w, t)
}

// HandleTunnelRemove removes a tunnel. DELETE /api/tunnel/tunnels/{id}?env=&force=true
func (h *Handler) HandleTunnelRemove(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	force := r.URL.Query().Get("force") == "true"
	t, gone, err := h.svc.RemoveTunnel(r.Context(), userID, envID, id, force)
	if err != nil {
		h.fail(w, r, err, i18n.ErrRemoveFailed, "tunnel remove failed", "env", envID, "id", id)
		return
	}
	hostnames := make([]string, 0, len(gone))
	withdrawn := make([]map[string]any, 0, len(gone))
	for _, e := range gone {
		hostnames = append(hostnames, e.Hostname)
		withdrawn = append(withdrawn, map[string]any{
			"hostname": e.Hostname, "target": e.Target, "port": e.Port, "listen_port": e.ListenPort, "funnel": e.Funnel,
		})
	}
	h.audit(r, "tunnel", "removed", id, t.Name, envID, "warning", tunnelAudit(t),
		map[string]any{"hostnames": hostnames, "exposures": withdrawn, "force": force})
	response.OK(w, map[string]string{"id": id})
}

// HandleExposureList lists a tunnel's exposures. GET /api/tunnel/tunnels/{id}/exposures?env=
func (h *Handler) HandleExposureList(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	list, err := h.svc.Exposures(r.Context(), userID, envID, id)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "tunnel exposure list failed", "env", envID, "id", id)
		return
	}
	response.OK(w, list)
}

// tunnelAudit is what an audit row records about the tunnel an action touched: where its connector runs
// and under which provider. It carries no secret and not even a vault name.
func tunnelAudit(t Tunnel) map[string]any {
	return map[string]any{
		"tunnel_id": t.ID, "tunnel_name": t.Name, "provider": t.Provider, "placement": t.Placement,
		"stack": t.Stack, "network": t.Network,
	}
}

// exposureAudit is what an exposure audit row records beyond the entity: where the service is published and what to.
func exposureAudit(e Exposure, tunnelID string) map[string]any {
	return map[string]any{
		"tunnel_id": tunnelID, "hostname": e.Hostname, "target": e.Target, "port": e.Port,
		"listen_port": e.ListenPort, "funnel": e.Funnel, "managed_by": e.ManagedBy,
	}
}

// HandleTargets lists the containers a tunnel may publish. GET /api/tunnel/tunnels/{id}/targets?env=
func (h *Handler) HandleTargets(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	list, err := h.svc.Targets(r.Context(), userID, envID, id)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "tunnel targets failed", "env", envID, "id", id)
		return
	}
	response.OK(w, list)
}

// HandleExpose publishes a service. POST /api/tunnel/tunnels/{id}/exposures?env=
func (h *Handler) HandleExpose(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in ExposureInput
	if err := response.Decode(w, r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	id := chi.URLParam(r, "id")
	e, err := h.svc.Expose(r.Context(), userID, envID, id, in, "")
	if err != nil {
		h.fail(w, r, err, i18n.ErrExposeFailed, "tunnel expose failed", "env", envID, "id", id, "host", in.Hostname)
		return
	}
	t, _ := h.svc.Tunnel(r.Context(), envID, id)
	h.audit(r, "exposure", "created", e.ID, e.Hostname, envID, "warning", exposureAudit(e, id), tunnelAudit(t))
	response.Created(w, e)
}

// HandleUnexpose stops publishing a service. DELETE /api/tunnel/tunnels/{id}/exposures/{exposureId}?env=
func (h *Handler) HandleUnexpose(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	id, exposureID := chi.URLParam(r, "id"), chi.URLParam(r, "exposureId")
	t, e, err := h.svc.Unexpose(r.Context(), userID, envID, id, exposureID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrRemoveFailed, "tunnel unexpose failed", "env", envID, "id", id, "exposure", exposureID)
		return
	}
	h.audit(r, "exposure", "removed", exposureID, e.Hostname, envID, "warning", exposureAudit(e, id), tunnelAudit(t))
	response.OK(w, map[string]string{"id": exposureID})
}

// HandleSweep removes connectors whose tunnel is gone. POST /api/tunnel/sweep?env=
func (h *Handler) HandleSweep(w http.ResponseWriter, r *http.Request) {
	_, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	removed, err := h.svc.Sweep(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrRemoveFailed, "tunnel sweep failed", "env", envID)
		return
	}
	if len(removed) > 0 {
		h.audit(r, "connector", "swept", envID, envID, envID, "warning")
	}
	response.OK(w, map[string][]string{"removed": removed})
}

// HandleHostnameRequest publishes a hostname. POST /api/tunnel/hostnames?env=
func (h *Handler) HandleHostnameRequest(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in HostnameRequest
	if err := response.Decode(w, r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	st, err := h.svc.RequestHostname(r.Context(), userID, envID, in)
	if err != nil {
		h.fail(w, r, err, i18n.ErrExposeFailed, "tunnel hostname request failed", "env", envID, "host", in.Hostname)
		return
	}
	h.audit(r, "hostname", "requested", st.Hostname, st.Hostname, envID, "warning",
		map[string]any{"hostname": st.Hostname, "target": in.Upstream.Target, "port": in.Upstream.Port, "funnel": false})
	response.OK(w, translateState(r, st))
}

// translateState fills Detail from the message code the plugin reported, in the caller's language, and names
// the missing container, so the host shows a readable reason without the plugin hard-coding English.
func translateState(r *http.Request, st HostnameState) HostnameState {
	if st.Code == codeTargetMissing {
		st.Detail = st.Container + ": " + i18n.T(i18n.FromRequest(r), i18n.ErrTargetMissing)
	}
	return st
}

// HandleHostnameStatus reads a hostname's state. GET /api/tunnel/hostnames?env=&hostname=
func (h *Handler) HandleHostnameStatus(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	host := r.URL.Query().Get("hostname")
	st, err := h.svc.HostnameStatus(r.Context(), userID, envID, host)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "tunnel hostname status failed", "env", envID, "host", host)
		return
	}
	response.OK(w, translateState(r, st))
}

// HandleHostnameRelease gives a hostname back. DELETE /api/tunnel/hostnames?env=&hostname=
func (h *Handler) HandleHostnameRelease(w http.ResponseWriter, r *http.Request) {
	userID, envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	host := r.URL.Query().Get("hostname")
	t, e, err := h.svc.ReleaseHostname(r.Context(), userID, envID, host)
	if err != nil {
		h.fail(w, r, err, i18n.ErrRemoveFailed, "tunnel hostname release failed", "env", envID, "host", host)
		return
	}
	if e.ID != "" {
		// Nothing was withdrawn for a hostname that was unknown or made by hand, so nothing is recorded.
		h.audit(r, "hostname", "released", host, host, envID, "warning", exposureAudit(e, t.ID), tunnelAudit(t))
	}
	response.OK(w, map[string]string{"hostname": host})
}
