// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// balBridgeTTL is how long a host's bridge list is trusted when planning; a move about to run
// asks again, because a bridge can be removed between the plan and the migration.
const balBridgeTTL = 5 * time.Minute

// BalancePool names a storage pool a group lands guests on. The pool table is addon-compute's
// and unreadable here, so the group carries what a migration needs to address it.
type BalancePool struct {
	ID      string `json:"id"`
	Backend string `json:"backend"`
	Target  string `json:"target"`
}

func (p BalancePool) ref() PoolRef { return PoolRef{ID: p.ID, Backend: p.Backend, Target: p.Target} }

// balPools is the pool choices of one or more groups.
type balPools struct {
	// Default serves a host with neither a pool of its own nor a guest to learn one from.
	Default *BalancePool
	ByEnv   map[string]BalancePool
	// Bridges renames a guest's bridges on hosts that call them something else.
	Bridges balBridgeMaps
}

// pools is the group's pool choices in the form the planner inputs take.
func (g BalanceGroup) pools() balPools {
	p := balPools{Default: g.DefaultPool, ByEnv: g.HostPools}
	p.Bridges.merge(g)
	return p
}

// merge adds another group's choices without overriding what is already set, so a host in two
// groups keeps the first answer.
func (p *balPools) merge(g BalanceGroup) {
	if p.ByEnv == nil {
		p.ByEnv = map[string]BalancePool{}
	}
	for env, pool := range g.HostPools {
		if _, ok := p.ByEnv[env]; !ok {
			p.ByEnv[env] = pool
		}
	}
	if p.Default == nil {
		p.Default = g.DefaultPool
	}
	p.Bridges.merge(g)
}

// poolForHost settles where a guest moved onto envID lands. A pool the group names for that host
// wins; otherwise the pool its guests already use, so an unconfigured group behaves as before;
// otherwise the group's default, which is what lets an empty host receive its first guest.
func (s *Service) poolForHost(ctx context.Context, envID string, pools balPools) (PoolRef, bool, error) {
	if pool, ok := pools.ByEnv[envID]; ok {
		return pool.ref(), true, nil
	}
	ref, found, err := s.targetPool(ctx, envID)
	if err != nil || found {
		return ref, found, err
	}
	if pools.Default != nil {
		return pools.Default.ref(), true, nil
	}
	return PoolRef{}, false, nil
}

// validateGroupPools checks the pools a group body names and returns the cleaned set. A host
// pool must belong to a host of the group, and a pool this plugin has already seen on that host
// must match what is on record, so the group cannot redefine a pool.
func (s *Service) validateGroupPools(ctx context.Context, g BalanceGroup, in BalanceGroupInput) (BalanceGroup, error) {
	if in.DefaultPool != nil {
		g.DefaultPool = nil
		if pool := trimPool(*in.DefaultPool); pool.ID != "" {
			if err := validatePoolShape(pool.ref()); err != nil {
				return g, fmt.Errorf("%w: the default pool: %v", ErrBalanceInvalid, err)
			}
			g.DefaultPool = &pool
		}
	}
	if in.HostPools != nil {
		g.HostPools = map[string]BalancePool{}
		for env, raw := range in.HostPools {
			pool := trimPool(raw)
			if pool.ID == "" {
				continue
			}
			if !containsString(g.EnvironmentIDs, env) {
				return g, fmt.Errorf("%w: a pool is named for a host that is not in the group", ErrBalanceInvalid)
			}
			resolved, err := s.resolvePool(ctx, env, pool.ref())
			if err != nil {
				return g, fmt.Errorf("%w: the pool for host %s: %v", ErrBalanceInvalid, env, err)
			}
			g.HostPools[env] = BalancePool{ID: resolved.ID, Backend: resolved.Backend, Target: resolved.Target}
		}
	}
	for env := range g.HostPools {
		if !containsString(g.EnvironmentIDs, env) {
			delete(g.HostPools, env)
		}
	}
	return g, nil
}

func trimPool(p BalancePool) BalancePool {
	return BalancePool{ID: strings.TrimSpace(p.ID), Backend: strings.TrimSpace(p.Backend), Target: strings.TrimSpace(p.Target)}
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// saveGroupPools replaces a group's pool rows; environment_id is empty for the default pool.
func (s *Service) saveGroupPools(ctx context.Context, g BalanceGroup) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_pools WHERE group_id = ?`, g.ID); err != nil {
		return fmt.Errorf("saving the group's pools: %w", err)
	}
	insert := func(env string, p BalancePool) error {
		_, err := s.db.Exec(ctx, `
			INSERT INTO plugin_addon_kvm_balance_pools (group_id, environment_id, pool_id, backend, target)
			VALUES (?, ?, ?, ?, ?)`, g.ID, env, p.ID, p.Backend, p.Target)
		if err != nil {
			return fmt.Errorf("saving the group's pools: %w", err)
		}
		return nil
	}
	if g.DefaultPool != nil {
		if err := insert("", *g.DefaultPool); err != nil {
			return err
		}
	}
	envs := make([]string, 0, len(g.HostPools))
	for env := range g.HostPools {
		envs = append(envs, env)
	}
	sort.Strings(envs)
	for _, env := range envs {
		if err := insert(env, g.HostPools[env]); err != nil {
			return err
		}
	}
	return nil
}

// attachGroupPools reads every group's pool rows and fills them into groups.
func (s *Service) attachGroupPools(ctx context.Context, groups []BalanceGroup) error {
	if len(groups) == 0 {
		return nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT group_id, environment_id, pool_id, backend, target
		  FROM plugin_addon_kvm_balance_pools LIMIT ?`, maxRows)
	if err != nil {
		return fmt.Errorf("reading the groups' pools: %w", err)
	}
	defer func() { _ = rows.Close() }()
	index := map[string]int{}
	for i, g := range groups {
		index[g.ID] = i
	}
	for rows.Next() {
		var groupID, env string
		var pool BalancePool
		if err := rows.Scan(&groupID, &env, &pool.ID, &pool.Backend, &pool.Target); err != nil {
			return fmt.Errorf("reading the groups' pools: %w", err)
		}
		i, ok := index[groupID]
		if !ok {
			continue
		}
		if env == "" {
			p := pool
			groups[i].DefaultPool = &p
			continue
		}
		if groups[i].HostPools == nil {
			groups[i].HostPools = map[string]BalancePool{}
		}
		groups[i].HostPools[env] = pool
	}
	return rows.Err()
}

// hostBridges returns the bridges envID has. known is false when the host could not be asked,
// which callers read as "do not hold a guest back for it". fresh skips the cache.
func (s *Service) hostBridges(ctx context.Context, envID string, fresh bool) (bridges map[string]bool, known bool) {
	s.hostCapMu.Lock()
	cached, ok := s.hostCaps[envID]
	s.hostCapMu.Unlock()
	if ok && cached.bridgesKnown && !fresh && time.Since(cached.at) < balBridgeTTL {
		return cached.bridges, true
	}
	if s.rpc == nil {
		return nil, false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	probe, err := s.rpc.Probe(probeCtx, envID)
	if err != nil {
		return nil, false
	}
	entry := cachedHostCap{
		threads: probe.HostCPUs, memMB: probe.HostMemoryBytes / (1024 * 1024), at: time.Now(),
	}.withLinks(probe)
	if probe.HostCPUs > 0 && probe.HostMemoryBytes > 0 {
		s.hostCapMu.Lock()
		if s.hostCaps == nil {
			s.hostCaps = map[string]cachedHostCap{}
		}
		s.hostCaps[envID] = entry
		s.hostCapMu.Unlock()
	}
	return entry.bridges, true
}

// hostParents returns the macvlan-capable links envID has. known is false when the host could
// not be asked or its agent predates the probe field, which callers read as "not verifiable".
func (s *Service) hostParents(ctx context.Context, envID string, fresh bool) (parents map[string]bool, known bool) {
	s.hostCapMu.Lock()
	cached, ok := s.hostCaps[envID]
	s.hostCapMu.Unlock()
	if ok && cached.parentsKnown && !fresh && time.Since(cached.at) < balBridgeTTL {
		return cached.parents, true
	}
	if s.rpc == nil {
		return nil, false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	probe, err := s.rpc.Probe(probeCtx, envID)
	if err != nil || !probe.MacvlanKnown {
		return nil, false
	}
	entry := cachedHostCap{
		threads: probe.HostCPUs, memMB: probe.HostMemoryBytes / (1024 * 1024), at: time.Now(),
	}.withLinks(probe)
	if probe.HostCPUs > 0 && probe.HostMemoryBytes > 0 {
		s.hostCapMu.Lock()
		if s.hostCaps == nil {
			s.hostCaps = map[string]cachedHostCap{}
		}
		s.hostCaps[envID] = entry
		s.hostCapMu.Unlock()
	}
	return entry.parents, true
}

// guestNetworks lists the host bridges a guest's interfaces attach to. A macvlan child sits on a
// physical link the probe does not list, so it is left out rather than guessed at.
func guestNetworks(nics []NIC) []string {
	seen := map[string]bool{}
	var out []string
	for _, nic := range nics {
		if (nic.AttachKind == "" || nic.AttachKind == "bridge") && nic.Bridge != "" && !seen[nic.Bridge] {
			seen[nic.Bridge] = true
			out = append(out, nic.Bridge)
		}
	}
	sort.Strings(out)
	return out
}

// rehomeForTarget settles how a guest's bridges map onto targetEnv: the interfaces to re-home
// through the migration request, and the bridges still missing there once the map is applied,
// asked fresh. An unanswered probe reports nothing missing, because the migration would meet the
// same failure and say so itself.
func (s *Service) rehomeForTarget(ctx context.Context, vmID, targetEnv string, pools balPools) (nics []MigrateNIC, missing []string) {
	vm, err := s.Get(ctx, vmID)
	if err != nil {
		return nil, nil
	}
	names := pools.Bridges.forHost(targetEnv)
	nics = rewriteNICs(vm.NICs, names)
	if have, known := s.hostBridges(ctx, targetEnv, true); known {
		for _, name := range guestNetworks(vm.NICs) {
			if want := resolveBridge(names, name); !have[want] {
				missing = append(missing, bridgeLabel(name, want))
			}
		}
	}
	if parents, known := s.hostParents(ctx, targetEnv, true); known {
		for _, name := range guestUnverified(vm.NICs) {
			if !parents[name] {
				missing = append(missing, name+" (macvlan)")
			}
		}
	}
	return nics, missing
}

// bridgeLabel names a missing bridge, with the bridge it was mapped to when the map renamed it.
func bridgeLabel(name, want string) string {
	if want == name {
		return name
	}
	return name + " -> " + want
}
