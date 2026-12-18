// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// janitorInterval is how often the janitor compares exposures with the containers that are running.
const janitorInterval = 30 * time.Second

// Reconcile compares every exposure of an environment with the containers running now.
//
// An exposure is dialled by a name, and a name whose container is stopped or removed is no longer
// guaranteed to resolve inside Docker: its DNS forwards the name to the host's resolver, where a search
// domain can turn `nas` into `nas.lan`. So an exposure whose target container is missing is suspended
// (Cloudflare answers 503 for the hostname and keeps the DNS record this plugin owns, a Tailscale node
// stops serving it) and resumed automatically when the same container, with the same name, is back.
//
// userID is the user whose vault access reads the Cloudflare API token. With no user (the janitor) a
// Cloudflare exposure cannot be changed and is left for the next pass that has one; a Tailscale node
// needs no credential and is always handled. When Docker cannot be listed nothing is changed.
func (s *Service) Reconcile(ctx context.Context, userID, envID string) error {
	tunnels, err := s.st.tunnels(ctx, envID)
	if err != nil || len(tunnels) == 0 {
		return err
	}
	all, err := s.eng.Containers(ctx, envID)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range tunnels {
		exposures, err := s.st.exposures(ctx, t.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		changed := false
		for _, e := range exposures {
			present := targetPresent(t, e, all)
			var did bool
			switch {
			case !present && !e.Suspended:
				did, err = s.suspend(ctx, userID, t, e)
			case present && e.Suspended:
				did, err = s.resume(ctx, userID, t, e)
			}
			changed = changed || did
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", e.Hostname, err))
			}
		}
		if changed && t.Provider == ProviderTailscale {
			current, err := s.st.exposures(ctx, t.ID)
			if err == nil {
				err = s.eng.PutFile(ctx, envID, t.Container, serveFile(current))
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// reconcileQuietly runs Reconcile on a request path: a failure is logged and never fails the request.
func (s *Service) reconcileQuietly(ctx context.Context, userID, envID string) {
	if err := s.Reconcile(ctx, userID, envID); err != nil {
		s.logError("tunnel: reconciling exposures with their containers", "env", envID, "error", err)
	}
}

// ReconcileAll is the janitor's pass over every environment that has a tunnel.
func (s *Service) ReconcileAll(ctx context.Context) {
	envs, err := s.st.environmentsWithTunnels(ctx)
	if err != nil {
		s.logError("tunnel: listing environments for the janitor", "error", err)
		return
	}
	for _, env := range envs {
		s.reconcileQuietly(ctx, "", env)
	}
}

func (s *Service) suspend(ctx context.Context, userID string, t Tunnel, e Exposure) (bool, error) {
	if t.Provider == ProviderCloudflare {
		if userID == "" {
			return false, nil
		}
		api, err := s.cloudflare(ctx, userID, t)
		if err != nil {
			return false, err
		}
		if err := api.SetService(ctx, t.scope(), e.Hostname, exposureService(e), suspendedService); err != nil {
			return false, err
		}
	}
	if err := s.st.setSuspended(ctx, e.ID, true, now()); err != nil {
		return false, err
	}
	s.emit(userID, "plugin.tunnel.exposure.suspended", t, e)
	return true, nil
}

func (s *Service) resume(ctx context.Context, userID string, t Tunnel, e Exposure) (bool, error) {
	if t.Placement == PlacementEnvironment {
		if errs := s.eng.Connect(ctx, t.EnvironmentID, t.networkName(), []string{e.Container}); errs[e.Container] != nil {
			return false, errs[e.Container]
		}
	}
	if t.Provider == ProviderCloudflare {
		if userID == "" {
			return false, nil
		}
		api, err := s.cloudflare(ctx, userID, t)
		if err != nil {
			return false, err
		}
		if err := api.SetService(ctx, t.scope(), e.Hostname, suspendedService, exposureService(e)); err != nil {
			return false, err
		}
	}
	if err := s.st.setSuspended(ctx, e.ID, false, ""); err != nil {
		return false, err
	}
	s.emit(userID, "plugin.tunnel.exposure.resumed", t, e)
	return true, nil
}

// emit audits a state change the plugin made on its own. A change with no user is recorded as the system.
func (s *Service) emit(userID, event string, t Tunnel, e Exposure) {
	if s.audits == nil {
		return
	}
	fields := map[string]any{
		"entity_type": "exposure", "entity_id": e.ID, "entity_name": e.Hostname,
		"environment_id": t.EnvironmentID, "severity": "warning", "user_id": userID,
	}
	if userID == "" {
		fields["username"] = "system"
	}
	for k, v := range exposureAudit(e, t.ID) {
		fields[k] = v
	}
	for k, v := range tunnelAudit(t) {
		fields[k] = v
	}
	fields["container"] = e.Container
	if err := s.audits.Emit(event, fields); err != nil {
		s.logError("tunnel: audit emit failed", "event", event, "error", err)
	}
}

// runJanitor calls tick every interval until ctx is cancelled and then returns, so the goroutine that runs
// it is stopped by Shutdown and never outlives the plugin.
func runJanitor(ctx context.Context, interval time.Duration, tick func(context.Context)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tick(ctx)
		}
	}
}
