// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// pluginLogger is the slice of the host logger the plugin writes to.
type pluginLogger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
	Debug(msg string, args ...any)
}

// Service holds the tunnel business logic: no HTTP, no SQL.
type Service struct {
	st     *store
	eng    engineAPI
	cf     func(token string) cloudflareAPI
	vault  vaultView
	reveal revealChecker
	logger pluginLogger
	audits auditSink
}

func (s *Service) logError(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Error(msg, args...)
	}
}

func (s *Service) cloudflare(ctx context.Context, userID string, t Tunnel) (cloudflareAPI, error) {
	token, err := s.secret(ctx, userID, t, t.APITokenSecret, "apiToken")
	if err != nil {
		return nil, err
	}
	return s.cf(token), nil
}

func (t Tunnel) scope() cfScope {
	return cfScope{Account: t.AccountID, Tunnel: t.TunnelID, Zone: t.ZoneID}
}

// Tunnels lists the environment's tunnels with their connector state and exposure count.
func (s *Service) Tunnels(ctx context.Context, userID, envID string) ([]Tunnel, error) {
	s.reconcileQuietly(ctx, userID, envID)
	list, err := s.st.tunnels(ctx, envID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Exposures, err = s.st.exposureCount(ctx, list[i].ID); err != nil {
			return nil, err
		}
		state, serr := s.eng.State(ctx, envID, list[i].Container)
		switch {
		case serr != nil:
			list[i].State = "unknown"
		case state == "":
			list[i].State = "missing"
		default:
			list[i].State = state
		}
	}
	return list, nil
}

// CreateTunnel validates the settings, proves the credentials, then starts the connector. Nothing is
// stored until the connector is up, so a failed create leaves no row and no container behind.
func (s *Service) CreateTunnel(ctx context.Context, userID, envID string, in TunnelInput) (Tunnel, error) {
	in.Normalize()
	if err := in.Validate(); err != nil {
		return Tunnel{}, err
	}
	// A connector is a container the user starts, on the stack's network for a sidecar, so creating one
	// needs the container permission and not only tunnel.manage.
	if err := s.requireContainerManage(userID, envID); err != nil {
		return Tunnel{}, err
	}
	existing, err := s.st.tunnels(ctx, envID)
	if err != nil {
		return Tunnel{}, err
	}
	for _, e := range existing {
		if e.Name == in.Name {
			return Tunnel{}, ErrTunnelExists
		}
	}
	t := Tunnel{
		ID: newID(), EnvironmentID: envID, Name: in.Name, Provider: in.Provider, Placement: in.Placement,
		Stack: in.Stack, Network: in.Network, TokenSecret: in.TokenSecret, APITokenSecret: in.APITokenSecret,
		AccountID: in.AccountID, TunnelID: in.TunnelID, ZoneID: in.ZoneID, ZoneName: in.ZoneName,
		NodeName: in.NodeName, TailnetDomain: in.TailnetDomain, CreatedAt: now(), UpdatedAt: now(),
	}
	t.Container = t.containerName()
	secret, err := s.secret(ctx, userID, t, t.TokenSecret, "connectorToken")
	if err != nil {
		return Tunnel{}, err
	}
	fail := func(err error) (Tunnel, error) {
		s.releaseVault(ctx, t.ID)
		return Tunnel{}, err
	}
	if t.Provider == ProviderCloudflare {
		api, err := s.cloudflare(ctx, userID, t)
		if err != nil {
			return fail(err)
		}
		if err := api.Check(ctx, t.scope()); err != nil {
			return fail(err)
		}
	}
	spec, err := buildSpec(t, secret, nil)
	if err != nil {
		return fail(err)
	}
	if err := s.eng.Deploy(ctx, envID, spec); err != nil {
		return fail(err)
	}
	if err := s.st.insertTunnel(ctx, t); err != nil {
		if rerr := s.eng.Remove(ctx, envID, t); rerr != nil {
			s.logError("tunnel: rolling back connector after a failed insert", "tunnel", t.ID, "error", rerr)
		}
		return fail(err)
	}
	return t, nil
}

// Tunnel reads one tunnel of the environment.
func (s *Service) Tunnel(ctx context.Context, envID, tunnelID string) (Tunnel, error) {
	return s.st.tunnel(ctx, envID, tunnelID)
}

// Exposures lists what a tunnel publishes.
func (s *Service) Exposures(ctx context.Context, userID, envID, tunnelID string) ([]Exposure, error) {
	if _, err := s.st.tunnel(ctx, envID, tunnelID); err != nil {
		return nil, err
	}
	s.reconcileQuietly(ctx, userID, envID)
	return s.st.exposures(ctx, tunnelID)
}

// Expose publishes target:port under a hostname. managedBy marks an exposure created for the
// hostname-provider contract, the only kind a release may remove.
func (s *Service) Expose(ctx context.Context, userID, envID, tunnelID string, in ExposureInput, managedBy string) (Exposure, error) {
	in.Hostname = strings.ToLower(strings.TrimSpace(in.Hostname))
	in.Target = strings.TrimSpace(in.Target)
	if err := ValidHost(in.Hostname); err != nil {
		return Exposure{}, err
	}
	if err := ValidTarget(in.Target); err != nil {
		return Exposure{}, err
	}
	if err := ValidPort(in.Port); err != nil {
		return Exposure{}, err
	}
	s.reconcileQuietly(ctx, userID, envID)
	t, err := s.st.tunnel(ctx, envID, tunnelID)
	if err != nil {
		return Exposure{}, err
	}
	if !t.ServesHost(in.Hostname) {
		return Exposure{}, fmt.Errorf("%w: this tunnel does not serve %s", ErrInvalidHost, in.Hostname)
	}
	if in.Funnel && (t.Provider != ProviderTailscale || !in.ConfirmFunnel) {
		if t.Provider != ProviderTailscale {
			return Exposure{}, bad("funnel", "applies to tailscale only")
		}
		return Exposure{}, ErrConfirmRequired
	}
	target, err := s.resolveTarget(ctx, userID, t, in.Target)
	if err != nil {
		return Exposure{}, err
	}
	if err := ValidTarget(target.Name); err != nil {
		return Exposure{}, err
	}
	in.Target = target.Name
	existing, err := s.st.exposures(ctx, t.ID)
	if err != nil {
		return Exposure{}, err
	}
	for _, e := range existing {
		if e.Hostname != in.Hostname {
			continue
		}
		if e.Target == in.Target && e.Port == in.Port {
			return e, nil
		}
		if t.Provider == ProviderCloudflare || managedBy != "" {
			return Exposure{}, ErrExposureExists
		}
	}
	e := Exposure{ID: newID(), TunnelID: t.ID, Hostname: in.Hostname, Target: in.Target, Port: in.Port,
		Container: target.Container, ManagedBy: managedBy, CreatedAt: now()}
	if t.Placement == PlacementEnvironment {
		if errs := s.eng.Connect(ctx, envID, t.networkName(), []string{target.Container}); errs[target.Container] != nil {
			s.logError("tunnel: joining target to the tunnel network", "target", target.Container, "error", errs[target.Container])
			return Exposure{}, fmt.Errorf("%w: %s could not be reached", ErrInvalidTarget, in.Target)
		}
	}
	switch t.Provider {
	case ProviderCloudflare:
		api, err := s.cloudflare(ctx, userID, t)
		if err != nil {
			return Exposure{}, err
		}
		if e.DNSRecordID, err = api.Expose(ctx, t.scope(), e.Hostname, exposureService(e), dnsMarker(e)); err != nil {
			return Exposure{}, err
		}
	case ProviderTailscale:
		if e.ListenPort, err = freeListenPort(existing, in.ListenPort); err != nil {
			return Exposure{}, err
		}
		e.Funnel = in.Funnel
		if err := s.eng.PutFile(ctx, envID, t.Container, serveFile(append(existing, e))); err != nil {
			return Exposure{}, err
		}
	}
	if err := s.st.insertExposure(ctx, e); err != nil {
		s.undo(ctx, userID, t, e, existing)
		return Exposure{}, err
	}
	return e, nil
}

// exposureService is the origin URL the connector dials for an exposure.
func exposureService(e Exposure) string { return fmt.Sprintf("http://%s:%d", e.Target, e.Port) }

// dnsMarker is the comment that marks a DNS record as created by one exposure.
func dnsMarker(e Exposure) string { return dnsMarkerPrefix + e.ID }

// requireContainerManage refuses a user who may not manage containers where the tunnel would attach one.
func (s *Service) requireContainerManage(userID, envID string) error {
	if s.reveal == nil {
		return ErrContainerPermission
	}
	ok, err := s.reveal.HasPermission(userID, envID, permContainersManage)
	if err != nil {
		s.logError("tunnel: checking containers.manage", "error", err)
		return ErrContainerPermission
	}
	if !ok {
		return ErrContainerPermission
	}
	return nil
}

// resolveTarget turns the requested name into a container the tunnel may publish. An environment
// tunnel attaches the container to its own network, so that needs containers.manage.
func (s *Service) resolveTarget(ctx context.Context, userID string, t Tunnel, name string) (TargetInfo, error) {
	if t.Placement == PlacementEnvironment {
		if err := s.requireContainerManage(userID, t.EnvironmentID); err != nil {
			return TargetInfo{}, err
		}
	}
	all, err := s.eng.Containers(ctx, t.EnvironmentID)
	if err != nil {
		return TargetInfo{}, err
	}
	return matchTarget(t, all, name)
}

// Targets lists the containers a tunnel may publish, with the ports each exposes.
func (s *Service) Targets(ctx context.Context, userID, envID, tunnelID string) ([]TargetInfo, error) {
	t, err := s.st.tunnel(ctx, envID, tunnelID)
	if err != nil {
		return nil, err
	}
	if t.Placement == PlacementEnvironment {
		if err := s.requireContainerManage(userID, envID); err != nil {
			return nil, err
		}
	}
	all, err := s.eng.Containers(ctx, envID)
	if err != nil {
		return nil, err
	}
	return targetsFor(t, all), nil
}

// serveFile is the serve configuration file for a set of exposures. The set is validated before it is
// stored, so a render error here is a programming error and yields an empty configuration.
func serveFile(exposures []Exposure) FileSpec {
	live := make([]Exposure, 0, len(exposures))
	for _, e := range exposures {
		if !e.Suspended {
			live = append(live, e)
		}
	}
	body, err := buildServeConfig(live)
	if err != nil {
		body = []byte("{}")
	}
	return FileSpec{Path: servePath, Body: body, Mode: 0o644}
}

// undo reverses a provider-side change whose bookkeeping could not be stored.
func (s *Service) undo(ctx context.Context, userID string, t Tunnel, e Exposure, before []Exposure) {
	if err := s.withdraw(ctx, userID, t, e, before); err != nil {
		s.logError("tunnel: rolling back an exposure after a failed insert", "tunnel", t.ID, "host", e.Hostname, "error", err)
	}
}

// withdraw removes one exposure from the provider; rest is every other exposure the tunnel keeps.
func (s *Service) withdraw(ctx context.Context, userID string, t Tunnel, e Exposure, rest []Exposure) error {
	switch t.Provider {
	case ProviderCloudflare:
		api, err := s.cloudflare(ctx, userID, t)
		if err != nil {
			return err
		}
		service := exposureService(e)
		if e.Suspended {
			service = suspendedService // the rule was switched when the target went missing
		}
		return api.Unexpose(ctx, t.scope(), e.Hostname, service, e.DNSRecordID, dnsMarker(e))
	case ProviderTailscale:
		return s.eng.PutFile(ctx, t.EnvironmentID, t.Container, serveFile(rest))
	}
	return nil
}

// Unexpose stops publishing one exposure.
func (s *Service) Unexpose(ctx context.Context, userID, envID, tunnelID, exposureID string) (Tunnel, Exposure, error) {
	t, err := s.st.tunnel(ctx, envID, tunnelID)
	if err != nil {
		return Tunnel{}, Exposure{}, err
	}
	all, err := s.st.exposures(ctx, t.ID)
	if err != nil {
		return Tunnel{}, Exposure{}, err
	}
	var target Exposure
	rest := make([]Exposure, 0, len(all))
	for _, e := range all {
		if e.ID == exposureID {
			target = e
			continue
		}
		rest = append(rest, e)
	}
	if target.ID == "" {
		return Tunnel{}, Exposure{}, ErrExposureGone
	}
	if err := s.withdraw(ctx, userID, t, target, rest); err != nil {
		return Tunnel{}, Exposure{}, err
	}
	return t, target, s.st.deleteExposure(ctx, target.ID)
}

// RemoveTunnel withdraws every exposure from the provider, removes the connector and what it owns,
// and forgets the tunnel. Without force, a provider that refuses a withdrawal stops the removal with
// nothing deleted, so a retry is safe and no DNS record is orphaned silently.
func (s *Service) RemoveTunnel(ctx context.Context, userID, envID, tunnelID string, force bool) (Tunnel, []Exposure, error) {
	t, err := s.st.tunnel(ctx, envID, tunnelID)
	if err != nil {
		return Tunnel{}, nil, err
	}
	all, err := s.st.exposures(ctx, t.ID)
	if err != nil {
		return Tunnel{}, nil, err
	}
	if t.Provider == ProviderCloudflare {
		var failed []error
		for _, e := range all {
			if err := s.withdraw(ctx, userID, t, e, nil); err != nil {
				failed = append(failed, fmt.Errorf("%s: %w", e.Hostname, err))
			}
		}
		if len(failed) > 0 && !force {
			return Tunnel{}, nil, errors.Join(failed...)
		}
		for _, err := range failed {
			s.logError("tunnel: forced removal left a provider record behind", "tunnel", t.ID, "error", err)
		}
	}
	if err := s.eng.Remove(ctx, envID, t); err != nil {
		return Tunnel{}, nil, err
	}
	s.releaseVault(ctx, t.ID)
	return t, all, s.st.deleteTunnel(ctx, t.ID)
}

// Sweep removes connectors this plugin labelled whose tunnel no longer exists, and nothing else: a
// container without the managed label is never touched, whatever its name.
func (s *Service) Sweep(ctx context.Context, envID string) ([]string, error) {
	found, err := s.eng.Managed(ctx, envID)
	if err != nil {
		return nil, err
	}
	live, err := s.st.tunnelIDs(ctx, envID)
	if err != nil {
		return nil, err
	}
	removed := []string{}
	for _, c := range found {
		id := c.Labels[tunnelIDLabel]
		if c.Labels[managedLabel] != "true" || id == "" || live[id] || c.Labels[environmentLabel] != envID {
			continue
		}
		if err := s.eng.Remove(ctx, envID, Tunnel{ID: id}); err != nil {
			return removed, err
		}
		removed = append(removed, c.Name)
	}
	return removed, nil
}
