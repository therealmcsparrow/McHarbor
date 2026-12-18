// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"strings"
)

// managedByHostnames marks an exposure the hostname-provider created, the only kind a release may remove.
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
	// Code is the message code behind Detail when the plugin, not the provider, is the one reporting; the
	// handler translates it for the caller.
	Code string `json:"code,omitempty"`
	// Container names the missing target when Code is codeTargetMissing.
	Container string `json:"container,omitempty"`
}

// codeTargetMissing is reported for an exposure whose target container is stopped or gone.
const codeTargetMissing = "tunnel.target_missing"

// RequestHostname publishes host through the first tunnel of the environment that can serve it: a
// Cloudflare tunnel whose zone contains the name, or the Tailscale node the name belongs to. The same
// request twice is answered again; a hostname already pointing at another upstream is a conflict.
func (s *Service) RequestHostname(ctx context.Context, userID, envID string, req HostnameRequest) (HostnameState, error) {
	host := strings.ToLower(strings.TrimSpace(req.Hostname))
	if err := ValidHost(host); err != nil {
		return HostnameState{}, err
	}
	tunnels, err := s.st.tunnels(ctx, envID)
	if err != nil {
		return HostnameState{}, err
	}
	for _, t := range tunnels {
		if !t.ServesHost(host) {
			continue
		}
		in := ExposureInput{Hostname: host, Target: req.Upstream.Target, Port: req.Upstream.Port}
		if _, err := s.Expose(ctx, userID, envID, t.ID, in, managedByHostnames); err != nil {
			return HostnameState{}, err
		}
		return s.HostnameStatus(ctx, userID, envID, host)
	}
	return HostnameState{}, ErrNoProvider
}

// findExposure returns the first exposure of host across the environment's tunnels, with its tunnel.
func (s *Service) findExposure(ctx context.Context, envID, host string) (Tunnel, Exposure, bool, error) {
	tunnels, err := s.st.tunnels(ctx, envID)
	if err != nil {
		return Tunnel{}, Exposure{}, false, err
	}
	for _, t := range tunnels {
		list, err := s.st.exposures(ctx, t.ID)
		if err != nil {
			return Tunnel{}, Exposure{}, false, err
		}
		for _, e := range list {
			if e.Hostname == host {
				return t, e, true, nil
			}
		}
	}
	return Tunnel{}, Exposure{}, false, nil
}

// HostnameStatus reports failed when the provider refused the exposure, active once the connector
// is running, and pending until then.
func (s *Service) HostnameStatus(ctx context.Context, userID, envID, host string) (HostnameState, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	s.reconcileQuietly(ctx, userID, envID)
	t, e, ok, err := s.findExposure(ctx, envID, host)
	if err != nil {
		return HostnameState{}, err
	}
	if !ok {
		return HostnameState{}, ErrExposureGone
	}
	out := HostnameState{Hostname: host, Status: hostnamePending}
	if e.Suspended {
		out.Status, out.Code, out.Container = hostnameFailed, codeTargetMissing, e.Container
		return out, nil
	}
	if e.LastError != "" {
		out.Status, out.Detail = hostnameFailed, e.LastError
		return out, nil
	}
	if state, err := s.eng.State(ctx, envID, t.Container); err == nil && state == "running" {
		out.Status = hostnameActive
	}
	return out, nil
}

// ReleaseHostname withdraws host only when the hostname provider created it. An exposure made by
// hand is left alone, and a missing one is already released.
func (s *Service) ReleaseHostname(ctx context.Context, userID, envID, host string) (Tunnel, Exposure, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	if err := ValidHost(host); err != nil {
		return Tunnel{}, Exposure{}, err
	}
	t, e, ok, err := s.findExposure(ctx, envID, host)
	if err != nil || !ok || e.ManagedBy != managedByHostnames {
		return Tunnel{}, Exposure{}, err
	}
	return s.Unexpose(ctx, userID, envID, t.ID, e.ID)
}
