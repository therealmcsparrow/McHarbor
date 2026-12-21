// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/mount"
)

// ShipperView is one environment's row on the plugin page: its shipper, if any, and its
// tenant's retention. A connected store's retention is shown read-only.
type ShipperView struct {
	EnvironmentID   string   `json:"environmentId"`
	EnvironmentName string   `json:"environmentName"`
	Shipper         *Shipper `json:"shipper,omitempty"`
	RetentionDays   int      `json:"retentionDays"`
	IngestRateMB    int      `json:"ingestRateMb"`
	RetentionLocked bool     `json:"retentionLocked"`
}

// Shippers lists every environment that has a shipper or a tenant row.
// Only environments the requester holds loki.view on are listed: the route's own gate covers
// the selected environment, not the others this list spans.
func (s *Service) Shippers(ctx context.Context, userID string) ([]ShipperView, error) {
	st, err := s.db.store(ctx)
	if errors.Is(err, ErrNoStore) {
		return []ShipperView{}, nil
	}
	if err != nil {
		return nil, err
	}
	shippers, err := s.db.shippers(ctx)
	if err != nil {
		return nil, err
	}
	tenants, err := s.db.tenants(ctx)
	if err != nil {
		return nil, err
	}
	byEnv := map[string]*ShipperView{}
	var order []string
	view := func(env string) *ShipperView {
		if v, ok := byEnv[env]; ok {
			return v
		}
		v := &ShipperView{EnvironmentID: env, RetentionDays: DefaultRetentionDays, IngestRateMB: DefaultIngestRateMB, RetentionLocked: st.Mode == ModeConnect}
		if s.envs != nil {
			v.EnvironmentName = s.envs.Name(ctx, env)
		}
		byEnv[env] = v
		order = append(order, env)
		return v
	}
	for i := range shippers {
		view(shippers[i].EnvironmentID).Shipper = &shippers[i]
	}
	for _, t := range tenants {
		v := view(t.EnvironmentID)
		v.RetentionDays, v.IngestRateMB = t.RetentionDays, t.IngestRateMB
	}
	out := make([]ShipperView, 0, len(order))
	for _, env := range order {
		if s.allowed(userID, env, permLokiView) {
			out = append(out, *byEnv[env])
		}
	}
	return out, nil
}

// ShipperInput deploys one environment's shipper. Target is the cluster of a Kubernetes shipper.
type ShipperInput struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	// AcknowledgeSharedTenant accepts, for a single-tenant connected store, that environments
	// sharing the tenant can forge each other's labels. Needed once another environment ships.
	AcknowledgeSharedTenant bool `json:"acknowledgeSharedTenant"`
}

// sharedAck applies the shared-tenant rule to sh: on a shared store, an environment joining
// while another already ships needs the requester's acknowledgement, recorded on its row; an
// earlier acknowledgement for this environment carries over to a redeploy.
func (s *Service) sharedAck(ctx context.Context, st Store, userID string, in ShipperInput, sh *Shipper) error {
	if !sharedTenant(st) {
		return nil
	}
	shippers, err := s.db.shippers(ctx)
	if err != nil {
		return err
	}
	others := false
	for _, existing := range shippers {
		if existing.EnvironmentID == sh.EnvironmentID {
			sh.SharedAckBy, sh.SharedAckAt = existing.SharedAckBy, existing.SharedAckAt
			continue
		}
		others = true
	}
	switch {
	case in.AcknowledgeSharedTenant:
		sh.SharedAckBy, sh.SharedAckAt = userID, now()
	case others && sh.SharedAckBy == "":
		return ErrSharedAck
	}
	return nil
}

// shipperTargetFor is where and as whom envID's shipper pushes: McHarbor's gateway, its pinned
// certificate and the environment's own push token, in both modes.
func (s *Service) shipperTargetFor(ctx context.Context, st Store, envID, pushToken string) (shipperTarget, error) {
	push, err := pushURL(st.URL)
	if err != nil {
		return shipperTarget{}, err
	}
	t := shipperTarget{EnvironmentID: envID, EnvName: envID, PushURL: push, PushToken: pushToken, CAPEM: st.tlsCert}
	if s.envs != nil {
		t.EnvName = s.envs.Name(ctx, envID)
	}
	return t, nil
}

// DeployShipper starts or replaces envID's shipper. In deploy mode every deploy issues a fresh
// push token, so a redeploy rotates it and the old one stops working when the gateway reloads.
func (s *Service) DeployShipper(ctx context.Context, userID, envID string, in ShipperInput) (Shipper, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.db.store(ctx)
	if err != nil {
		return Shipper{}, err
	}
	sh := Shipper{EnvironmentID: envID, Kind: in.Kind}
	switch in.Kind {
	case ShipperDocker:
		if err := s.require(userID, envID, permContainersManage, ErrContainersPerm); err != nil {
			return Shipper{}, err
		}
	case ShipperKubernetes:
		if !reTarget.MatchString(in.Target) {
			return Shipper{}, fmt.Errorf("%w: cluster", ErrInvalidInput)
		}
		sh.Target = in.Target
	default:
		return Shipper{}, fmt.Errorf("%w: shipper kind", ErrInvalidInput)
	}
	if err := s.sharedAck(ctx, st, userID, in, &sh); err != nil {
		return Shipper{}, err
	}
	token, err := newToken()
	if err != nil {
		return Shipper{}, err
	}
	if sh.pushTokenSealed, err = s.sealed(token); err != nil {
		return Shipper{}, err
	}
	sh.pushTokenHash = tokenHash(token)
	target, err := s.shipperTargetFor(ctx, st, envID, token)
	if err != nil {
		return Shipper{}, err
	}
	if err := s.ensureTenant(ctx, envID); err != nil {
		return Shipper{}, err
	}
	sh.Status = StatusManifestIssued
	if in.Kind == ShipperDocker {
		sh.Status = StatusDeploying
	}
	if err := s.db.putShipper(ctx, sh); err != nil {
		return Shipper{}, err
	}
	if err := s.refreshStoreFiles(ctx, st); err != nil {
		return s.failShipper(ctx, sh, err)
	}
	if in.Kind == ShipperKubernetes {
		return sh, nil
	}
	id, err := s.runDockerShipper(ctx, target)
	if err != nil {
		return s.failShipper(ctx, sh, err)
	}
	sh.ContainerID, sh.Status = id, StatusRunning
	return sh, s.db.putShipper(ctx, sh)
}

func (s *Service) failShipper(ctx context.Context, sh Shipper, cause error) (Shipper, error) {
	sh.Status, sh.LastError = StatusFailed, cause.Error()
	if err := s.db.putShipper(ctx, sh); err != nil {
		return Shipper{}, errors.Join(cause, err)
	}
	return Shipper{}, cause
}

// ensureTenant gives a new environment the default retention the first time it ships.
func (s *Service) ensureTenant(ctx context.Context, envID string) error {
	tenants, err := s.db.tenants(ctx)
	if err != nil {
		return err
	}
	for _, t := range tenants {
		if t.EnvironmentID == envID {
			return nil
		}
	}
	return s.db.putTenant(ctx, Tenant{EnvironmentID: envID, RetentionDays: DefaultRetentionDays, IngestRateMB: DefaultIngestRateMB})
}

// refreshStoreFiles rewrites the gateway (both modes) and a deployed Loki's overrides. Callers hold s.mu.
func (s *Service) refreshStoreFiles(ctx context.Context, st Store) error {
	if st.Mode == ModeDeploy {
		if err := s.writeOverrides(ctx, st); err != nil {
			return err
		}
	}
	return s.refreshGateway(ctx, st)
}

func (s *Service) writeOverrides(ctx context.Context, st Store) error {
	tenants, err := s.db.tenants(ctx)
	if err != nil {
		return err
	}
	body, err := renderOverrides(tenants)
	if err != nil {
		return err
	}
	return s.eng.WriteFile(ctx, st.EnvironmentID, nameLoki, fileSpec{Path: lokiOverridesPath, Body: []byte(body), UID: lokiUID, Mode: 0o640})
}

// runDockerShipper starts the socket proxy on an internal network and Alloy on that network
// plus an outbound one. Alloy never mounts the Docker socket; the proxy mounts it read-only
// and answers GET and HEAD only, for the container, network, ping and version sections.
func (s *Service) runDockerShipper(ctx context.Context, t shipperTarget) (string, error) {
	cfg, err := renderDockerAlloy(t)
	if err != nil {
		return "", err
	}
	env := t.EnvironmentID
	if err := s.eng.EnsureNetwork(ctx, env, netShipInternal, true); err != nil {
		return "", err
	}
	if err := s.eng.EnsureNetwork(ctx, env, netShipEgress, false); err != nil {
		return "", err
	}
	if err := s.eng.EnsureVolume(ctx, env, volAlloy); err != nil {
		return "", err
	}
	if _, err := s.eng.Run(ctx, env, socketProxySpec()); err != nil {
		return "", err
	}
	return s.eng.Run(ctx, env, containerSpec{
		Name: nameAlloy, Image: alloyImage, User: "0",
		Cmd:      []string{"run", "--storage.path=/var/lib/alloy/data", "--server.http.listen-addr=127.0.0.1:12345", alloyConfigPath},
		Networks: []string{netShipEgress, netShipInternal},
		Mounts:   []mount.Mount{{Type: mount.TypeVolume, Source: volAlloy, Target: "/var/lib/alloy/data"}},
		Files:    []fileSpec{{Path: alloyConfigPath, Body: []byte(cfg), UID: 0, Mode: 0o600}},
	})
}

// socketProxySpec is the read-only Docker API in front of the shipper: the pinned nginx image
// serving only the GET paths in socketProxyPaths, on an internal network, publishing nothing.
// It runs as root because the socket is root's; it keeps Docker's default capabilities because
// nginx switches its worker's group at start. Container inspect remains readable with
// Config.Env removed by an njs filter.
func socketProxySpec() containerSpec {
	return containerSpec{
		Name: nameSocketProxy, Image: gatewayImage, KeepCaps: true, User: "0:0",
		Entrypoint: []string{"nginx"}, Cmd: []string{"-c", socketProxyConfPath, "-g", "daemon off;"},
		Networks: []string{netShipInternal},
		Mounts:   []mount.Mount{{Type: mount.TypeBind, Source: "/var/run/docker.sock", Target: "/var/run/docker.sock", ReadOnly: true}},
		Files: []fileSpec{
			{Path: socketProxyConfPath, Body: []byte(renderSocketProxy()), UID: 0, Mode: 0o644},
			{Path: socketProxyStripPath, Body: []byte(socketProxyStripJS), UID: 0, Mode: 0o644},
		},
	}
}

// RemoveShipper stops envID's shipper and revokes its push token. A Kubernetes shipper's
// cluster objects are the operator's to delete; McHarbor only stops accepting its pushes.
func (s *Service) RemoveShipper(ctx context.Context, userID, envID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.db.store(ctx)
	if err != nil {
		return err
	}
	sh, err := s.db.shipper(ctx, envID)
	if err != nil {
		return err
	}
	if sh.Kind == ShipperDocker {
		if err := s.require(userID, envID, permContainersManage, ErrContainersPerm); err != nil {
			return err
		}
		if err := s.eng.Remove(ctx, envID, []string{nameAlloy, nameSocketProxy}, []string{netShipInternal, netShipEgress}, []string{volAlloy}); err != nil {
			return err
		}
	}
	if err := s.db.deleteShipper(ctx, envID); err != nil {
		return err
	}
	return s.refreshStoreFiles(ctx, st)
}

// Manifest renders envID's Kubernetes shipper with its push token, and the cluster it is for.
func (s *Service) Manifest(ctx context.Context, envID string) (manifest, target string, err error) {
	st, err := s.db.store(ctx)
	if err != nil {
		return "", "", err
	}
	sh, err := s.db.shipper(ctx, envID)
	if err != nil {
		return "", "", err
	}
	if sh.Kind != ShipperKubernetes {
		return "", "", ErrNotKubernetes
	}
	token, err := s.unsealed(sh.pushTokenSealed)
	if err != nil {
		return "", "", err
	}
	t, err := s.shipperTargetFor(ctx, st, envID, token)
	if err != nil {
		return "", "", err
	}
	m, err := renderKubernetesManifest(t, alloyImage)
	return m, sh.Target, err
}

// SetRetention changes envID's retention and ingest limit. Loki rereads the overrides file
// within runtimeConfigPeriod. A connected Loki's limits are its operator's, not McHarbor's.
func (s *Service) SetRetention(ctx context.Context, envID string, t Tenant) (Tenant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.db.store(ctx)
	if err != nil {
		return Tenant{}, err
	}
	if st.Mode == ModeConnect {
		return Tenant{}, ErrRetentionRO
	}
	if err := validRetention(t.RetentionDays, t.IngestRateMB); err != nil {
		return Tenant{}, err
	}
	t.EnvironmentID = envID
	if err := s.db.putTenant(ctx, t); err != nil {
		return Tenant{}, err
	}
	return t, s.writeOverrides(ctx, st)
}

// queryPage is the store's answer to the host's query route.
type queryPage struct {
	Lines      []logLine `json:"lines"`
	NextCursor string    `json:"nextCursor,omitempty"`
	// Shared marks a shared single-tenant store: entries may come from any connected environment.
	Shared bool `json:"shared,omitempty"`
}

// Query searches envID's stored logs. The tenant and the environment matcher come from envID,
// which the route pinned; nothing in q can widen them.
func (s *Service) Query(ctx context.Context, envID string, q queryRequest) (queryPage, string, error) {
	if err := validateQuery(&q); err != nil {
		return queryPage{}, "", err
	}
	logql, err := buildLogQL(envID, q.Labels, q.Text, q.Mode)
	if err != nil {
		return queryPage{}, "", err
	}
	st, err := s.db.store(ctx)
	if err != nil {
		return queryPage{}, logql, err
	}
	target, err := s.readTarget(st, envID)
	if err != nil {
		return queryPage{}, logql, err
	}
	end := q.End
	if q.Cursor != "" {
		ns, err := strconv.ParseInt(q.Cursor, 10, 64)
		if err != nil {
			return queryPage{}, logql, fmt.Errorf("%w: cursor", ErrInvalidInput)
		}
		end = time.Unix(0, ns)
	}
	lines, err := s.loki.queryRange(ctx, target, logql, q.Start, end, q.Limit)
	if err != nil {
		return queryPage{}, logql, err
	}
	page := queryPage{Lines: lines, Shared: sharedTenant(st)}
	if page.Lines == nil {
		page.Lines = []logLine{}
	}
	if len(lines) == q.Limit {
		page.NextCursor = strconv.FormatInt(lines[len(lines)-1].Time.UnixNano(), 10)
	}
	return page, logql, nil
}

// Labels lists the values of each filter label in envID's stored logs over the range.
func (s *Service) Labels(ctx context.Context, envID string, start, end time.Time) (map[string][]string, error) {
	if start.IsZero() || end.IsZero() || !end.After(start) || end.Sub(start) > maxQueryRange {
		return nil, fmt.Errorf("%w: time range", ErrInvalidInput)
	}
	selector, err := buildLogQL(envID, nil, "", "contains")
	if err != nil {
		return nil, err
	}
	st, err := s.db.store(ctx)
	if err != nil {
		return nil, err
	}
	target, err := s.readTarget(st, envID)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, k := range filterKeys {
		values, err := s.loki.labelValues(ctx, target, k, strings.TrimSpace(selector), start, end)
		if err != nil {
			return nil, err
		}
		out[k] = values
	}
	return out, nil
}
