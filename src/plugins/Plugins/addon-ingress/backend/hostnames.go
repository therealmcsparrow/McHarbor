// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// managedByHostnames marks a route the hostname-provider created, the only kind a release may remove.
const managedByHostnames = "hostname-provider"

// Provisioning states the hostname-provider contract reports.
const (
	hostnamePending = "pending"
	hostnameActive  = "active"
	hostnameFailed  = "failed"
)

// HostnameRequest is the body of a hostname-provider request: the name to publish and the
// container the host wants it proxied to.
type HostnameRequest struct {
	Hostname string `json:"hostname"`
	Upstream struct {
		Target string `json:"target"`
		Port   int    `json:"port"`
	} `json:"upstream"`
}

// HostnameState is what the hostname-provider routes answer with.
type HostnameState struct {
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
}

// hostRoute finds the plain route a hostname request owns: the hostname with no path prefix.
func hostRoute(routes []Route, host string) (Route, bool) {
	for _, r := range routes {
		if r.Host == host && r.PathPrefix == "" {
			return r, true
		}
	}
	return Route{}, false
}

// RequestHostname publishes host as a route to target:port on the environment's controller.
// A route that already points at the same upstream is the same request, answered again; one
// pointing elsewhere is a conflict, never overwritten.
func (s *Service) RequestHostname(ctx context.Context, envID string, req HostnameRequest) (HostnameState, error) {
	host := strings.ToLower(strings.TrimSpace(req.Hostname))
	target := strings.TrimSpace(req.Upstream.Target)
	if err := ValidHost(host); err != nil {
		return HostnameState{}, err
	}
	if err := ValidTarget(target); err != nil {
		return HostnameState{}, err
	}
	if err := ValidPort(req.Upstream.Port); err != nil {
		return HostnameState{}, err
	}
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return HostnameState{}, err
	}
	if c == nil {
		return HostnameState{}, ErrNotInstalled
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return HostnameState{}, err
	}
	if existing, ok := hostRoute(routes, host); ok {
		if existing.Target != target || existing.Port != req.Upstream.Port {
			return HostnameState{}, ErrRouteExists
		}
		return s.HostnameStatus(ctx, envID, host)
	}
	if _, err := s.createRoute(ctx, envID, RouteInput{Host: host, Target: target, Port: req.Upstream.Port}, managedByHostnames); err != nil {
		return HostnameState{}, err
	}
	return s.HostnameStatus(ctx, envID, host)
}

// HostnameStatus reports a published hostname as failed when the proxy could not apply it,
// active once its certificate is stored and valid, and pending until then.
func (s *Service) HostnameStatus(ctx context.Context, envID, host string) (HostnameState, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return HostnameState{}, err
	}
	r, ok := hostRoute(routes, host)
	if !ok {
		return HostnameState{}, ErrRouteNotFound
	}
	out := HostnameState{Hostname: host, Status: hostnamePending}
	if r.LastError != "" {
		out.Status, out.Detail = hostnameFailed, r.LastError
		return out, nil
	}
	if certs, _ := s.certsIfRunning(ctx, envID); certs != nil {
		if c, ok := certs[host]; ok && c.DaysLeft > 0 {
			out.Status = hostnameActive
		}
	}
	return out, nil
}

// ReleaseHostname removes the plain route for host only when the hostname provider created it.
// A route made by hand carries no marker and is left alone, and a missing route is already released.
func (s *Service) ReleaseHostname(ctx context.Context, envID, host string) error {
	host = strings.ToLower(strings.TrimSpace(host))
	if err := ValidHost(host); err != nil {
		return err
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return err
	}
	r, ok := hostRoute(routes, host)
	if !ok || r.ManagedBy != managedByHostnames {
		return nil
	}
	_, err = s.DeleteRoute(ctx, envID, r.ID)
	return err
}

// HandleHostnameRequest publishes a hostname. POST /api/ingress/hostnames?env=
func (h *Handler) HandleHostnameRequest(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in HostnameRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	st, err := h.svc.RequestHostname(r.Context(), envID, in)
	if err != nil {
		h.fail(w, r, err, i18n.ErrSaveFailed, "ingress hostname request failed", "env", envID, "host", in.Hostname)
		return
	}
	h.audit(r, "hostname", "requested", st.Hostname, st.Hostname, envID, "warning")
	response.OK(w, st)
}

// HandleHostnameStatus reads a hostname's state. GET /api/ingress/hostnames?env=&hostname=
func (h *Handler) HandleHostnameStatus(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	host := r.URL.Query().Get("hostname")
	st, err := h.svc.HostnameStatus(r.Context(), envID, host)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress hostname status failed", "env", envID, "host", host)
		return
	}
	response.OK(w, st)
}

// HandleHostnameRelease gives a hostname back. DELETE /api/ingress/hostnames?env=&hostname=
func (h *Handler) HandleHostnameRelease(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	host := r.URL.Query().Get("hostname")
	if err := h.svc.ReleaseHostname(r.Context(), envID, host); err != nil {
		h.fail(w, r, err, i18n.ErrDeleteFailed, "ingress hostname release failed", "env", envID, "host", host)
		return
	}
	h.audit(r, "hostname", "released", host, host, envID, "warning")
	response.OK(w, map[string]string{"hostname": host})
}
