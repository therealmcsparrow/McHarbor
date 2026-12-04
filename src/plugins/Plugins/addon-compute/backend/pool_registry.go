// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"time"
)

// poolRegistryBudget bounds one reconcile pass, so a host that stops answering
// mid-pass cannot hold the goroutine that started it.
const poolRegistryBudget = 2 * time.Minute

// registerPool tells the pool's agent what the pool id means. This plugin is the only
// registrant: addon-kvm and addon-lxc name a pool by id and the agent resolves it.
//
// A failure is logged and never fails the operator's action. An agent below the
// registry's floor is refused by the host before anything is sent, and keeps trusting
// the guest plugins' stored copy; an offline agent is registered again when it connects.
func (s *Service) registerPool(ctx context.Context, pool Pool, removed bool) {
	if s.rpc == nil || pool.EnvironmentID == "" {
		return
	}
	err := s.rpc.PoolRegister(ctx, pool.EnvironmentID, PoolRef{ID: pool.ID, Backend: pool.Backend, Target: pool.Target}, removed)
	switch {
	case err == nil:
	case agentRPCCode(err) == rpcAgentOutdated, agentRPCCode(err) == rpcAgentOffline, agentRPCCode(err) == rpcNotAgentEnv:
		s.logger.Debug("compute: pool not registered with the agent", "pool", pool.ID, "env", pool.EnvironmentID, "error", err)
	default:
		s.logger.Warn("compute: registering the pool with the agent failed", "pool", pool.ID, "env", pool.EnvironmentID, "error", err)
	}
}

// ReconcilePoolRegistry registers every pool this plugin holds for envID, or for every
// environment when envID is empty. It runs at startup and on every agent handshake, so
// an agent that was reinstalled, or lost its registry file, is whole again before a
// guest asks for a pool.
func (s *Service) ReconcilePoolRegistry(ctx context.Context, envID string) {
	ctx, cancel := context.WithTimeout(ctx, poolRegistryBudget)
	defer cancel()
	pools, err := s.ListPools(ctx, envID)
	if err != nil {
		s.logger.Warn("compute: listing pools to register failed", "env", envID, "error", err)
		return
	}
	skip := map[string]bool{}
	for _, pool := range pools {
		if ctx.Err() != nil {
			return
		}
		if skip[pool.EnvironmentID] {
			continue
		}
		if s.rpc != nil {
			if ok, _ := s.rpc.Available(ctx, pool.EnvironmentID); !ok {
				skip[pool.EnvironmentID] = true
				continue
			}
		}
		s.registerPool(ctx, pool, false)
	}
}
