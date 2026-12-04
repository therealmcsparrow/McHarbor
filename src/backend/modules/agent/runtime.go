// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// RuntimeProber asks the daemon behind an environment which runtime it is, so the agent module
// needs no Docker client of its own and a test can answer without a daemon.
type RuntimeProber func(ctx context.Context, envID string) (docker.RuntimeInfo, error)

// DetectRuntime stores what probe learns about an agent environment's daemon. It exists because
// the agent hello carries only the API version, and a Podman host behind an agent would otherwise
// read as Docker until someone pressed Test connection.
func (s *Service) DetectRuntime(ctx context.Context, envID string, probe RuntimeProber) error {
	info, err := probe(ctx, envID)
	if err != nil {
		return fmt.Errorf("probing runtime of environment %s: %w", envID, err)
	}
	rootless := 0
	if info.Rootless {
		rootless = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE environments SET runtime = ?, runtime_rootless = ?, runtime_version = ? WHERE id = ?`,
		info.Runtime, rootless, info.Version, envID); err != nil {
		return fmt.Errorf("storing runtime of environment %s: %w", envID, err)
	}
	return nil
}

// detectRuntime runs DetectRuntime bounded by two call timeouts and logs a failure, because the
// agent handshake that started it has nobody to return an error to.
func (h *Handler) detectRuntime(ctx context.Context, envID string) {
	probeCtx, cancel := context.WithTimeout(ctx, 2*docker.CallTimeout)
	defer cancel()
	if err := h.service.DetectRuntime(probeCtx, envID, h.probeRuntimeThroughPool); err != nil {
		h.app.Logger.Warn("agent: runtime detection failed", "env", envID, "error", err)
	}
}

// probeRuntimeThroughPool probes an environment's daemon over whatever transport its pooled client
// uses, which for an agent environment is the agent's WebSocket.
func (h *Handler) probeRuntimeThroughPool(ctx context.Context, envID string) (docker.RuntimeInfo, error) {
	cli, err := h.app.DockerPool.GetContext(ctx, envID)
	if err != nil {
		return docker.RuntimeInfo{}, fmt.Errorf("getting client: %w", err)
	}
	return docker.ProbeRuntime(ctx, cli)
}
