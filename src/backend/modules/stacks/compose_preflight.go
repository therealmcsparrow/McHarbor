// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"

	"github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// composeCLIAvailable reports whether `docker compose version` runs on this host. It is a variable
// so a test can stand in for a host with and without the CLI.
var composeCLIAvailable = func(ctx context.Context) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("docker CLI not found: %w", err)
	}
	probeCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if err := exec.CommandContext(probeCtx, "docker", "compose", "version").Run(); err != nil {
		return fmt.Errorf("docker compose plugin not usable: %w", err)
	}
	return nil
}

// agentComposeCapability reports whether envID is an agent environment and what its agent said about
// compose_cli at handshake. It is a variable so a test can stand in for each gate state.
var agentComposeCapability = func(ctx context.Context, s *Service, envID string) (isAgent, has, known bool) {
	if s.dockerPool == nil || envID == "" || !s.dockerPool.IsAgentEnvContext(ctx, envID) {
		return false, false, false
	}
	conn, ok := s.dockerPool.AgentConnectionContext(ctx, envID)
	if !ok || conn == nil || conn.Transport == nil {
		return true, false, false
	}
	has, known = conn.Transport.ReportsCapability(agent.CapabilityComposeCLI)
	return true, has, known
}

// environmentRuntime returns the stored runtime of envID, resolving the default environment. A
// lookup failure reads as docker, so a database hiccup never blocks a deploy on a Docker host.
func (s *Service) environmentRuntime(ctx context.Context, envID string) string {
	if s.db == nil {
		return docker.RuntimeDocker
	}
	if s.dockerPool != nil {
		if resolved, err := s.dockerPool.ResolveEnvironmentIDContext(ctx, envID); err == nil {
			envID = resolved
		}
	}
	var runtime sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT runtime FROM environments WHERE id = ?`, envID).Scan(&runtime)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Warn("stacks: reading environment runtime", "env", envID, "error", err)
		}
		return docker.RuntimeDocker
	}
	if runtime.String == "" {
		return docker.RuntimeDocker
	}
	return runtime.String
}

// composePreflightRefusal returns the i18n code of an actionable refusal when a compose operation on
// envID cannot work, or "" to go ahead. An agent environment is refused only when its agent reported
// no compose CLI (an older agent is unknown and proceeds); otherwise only a Podman environment run from
// this host is checked, because a Docker host has always needed the same CLI.
func (s *Service) composePreflightRefusal(ctx context.Context, envID string) i18n.MsgCode {
	if isAgent, has, known := agentComposeCapability(ctx, s, envID); isAgent {
		if known && !has {
			slog.Warn("stacks: agent reports no docker compose", "env", envID)
			return ErrStackAgentComposeCLIMissing
		}
		return ""
	}
	if s.environmentRuntime(ctx, envID) != docker.RuntimePodman {
		return ""
	}
	if err := composeCLIAvailable(ctx); err != nil {
		slog.Warn("stacks: compose preflight failed on a Podman environment", "env", envID, "error", err)
		return ErrStackComposeCLIMissing
	}
	return ""
}
