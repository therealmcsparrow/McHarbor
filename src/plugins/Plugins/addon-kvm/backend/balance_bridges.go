// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// balMaxBridgeMap bounds one bridge map so a body cannot grow the table without limit.
const balMaxBridgeMap = 64

// bridgeNamePattern is what a Linux bridge may be called: the kernel caps an interface name at 15
// bytes, and the separators this plugin's CLI specs use are never part of one.
var bridgeNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,14}$`)

// balBridgeMaps says which bridge a guest's bridge becomes on a host whose bridge is named
// differently. Default applies on every host of the group; ByEnv is per target host and wins.
type balBridgeMaps struct {
	Default map[string]string
	ByEnv   map[string]map[string]string
}

// forHost is the map that applies on envID: the group-wide names with the host's own on top. It
// is nil when nothing is mapped, so an unmapped host costs the planner nothing.
func (m balBridgeMaps) forHost(envID string) map[string]string {
	if len(m.Default) == 0 && len(m.ByEnv[envID]) == 0 {
		return nil
	}
	out := make(map[string]string, len(m.Default)+len(m.ByEnv[envID]))
	for from, to := range m.Default {
		out[from] = to
	}
	for from, to := range m.ByEnv[envID] {
		out[from] = to
	}
	return out
}

// merge adds another group's maps without overriding a name already mapped, so a host in two
// groups keeps the first answer, as the pools do.
func (m *balBridgeMaps) merge(g BalanceGroup) {
	if m.Default == nil {
		m.Default = map[string]string{}
	}
	for from, to := range g.BridgeMap {
		if _, ok := m.Default[from]; !ok {
			m.Default[from] = to
		}
	}
	if m.ByEnv == nil {
		m.ByEnv = map[string]map[string]string{}
	}
	for env, names := range g.HostBridgeMaps {
		if m.ByEnv[env] == nil {
			m.ByEnv[env] = map[string]string{}
		}
		for from, to := range names {
			if _, ok := m.ByEnv[env][from]; !ok {
				m.ByEnv[env][from] = to
			}
		}
	}
}

// resolveBridge is the bridge a guest's bridge name becomes on a host with the given map.
func resolveBridge(names map[string]string, bridge string) string {
	if to, ok := names[bridge]; ok {
		return to
	}
	return bridge
}

// rewriteNICs lists the interfaces whose bridge the map renames, in the form a migration takes.
// Everything else about an interface is carried over, because the request replaces the whole
// attachment; a macvlan child has no bridge and is never touched.
func rewriteNICs(nics []NIC, names map[string]string) []MigrateNIC {
	var out []MigrateNIC
	for _, nic := range nics {
		if nic.AttachKind != "" && nic.AttachKind != "bridge" || nic.Bridge == "" {
			continue
		}
		to := resolveBridge(names, nic.Bridge)
		if to == nic.Bridge {
			continue
		}
		out = append(out, MigrateNIC{
			NICID: nic.ID, NetworkID: nic.NetworkID, Bridge: to, VLANTag: nic.VLANTag,
			AttachKind: nic.AttachKind, ParentLink: nic.ParentLink, LinkMode: nic.LinkMode,
		})
	}
	return out
}

// guestUnverified lists the host links a guest's macvlan interfaces stack on. A target whose agent
// reports its macvlan parents is checked against them; an older agent cannot, and the plan says so.
func guestUnverified(nics []NIC) []string {
	seen := map[string]bool{}
	var out []string
	for _, nic := range nics {
		if nic.AttachKind == "macvlan" && nic.ParentLink != "" && !seen[nic.ParentLink] {
			seen[nic.ParentLink] = true
			out = append(out, nic.ParentLink)
		}
	}
	sort.Strings(out)
	return out
}

// validBridgeMap cleans one source-to-target map and refuses a name no bridge can have.
func validBridgeMap(in map[string]string, what string) (map[string]string, error) {
	if len(in) > balMaxBridgeMap {
		return nil, fmt.Errorf("%w: %s names more than %d bridges", ErrBalanceInvalid, what, balMaxBridgeMap)
	}
	out := make(map[string]string, len(in))
	for from, to := range in {
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if from == "" && to == "" {
			continue
		}
		if !bridgeNamePattern.MatchString(from) || !bridgeNamePattern.MatchString(to) {
			return nil, fmt.Errorf("%w: %s maps %q to %q, which is not a bridge name", ErrBalanceInvalid, what, from, to)
		}
		if from != to {
			out[from] = to
		}
	}
	return out, nil
}

// validateGroupBridges checks the bridge maps a group body names against what the hosts report.
// A host map must belong to a host of the group and name a bridge that host has; a group-wide
// target must exist on at least one host that answered. A host that cannot be asked does not
// block the save, since the plan and the move ask again.
func (s *Service) validateGroupBridges(ctx context.Context, g BalanceGroup, in BalanceGroupInput) (BalanceGroup, error) {
	if in.BridgeMap != nil {
		clean, err := validBridgeMap(in.BridgeMap, "the group-wide bridge map")
		if err != nil {
			return g, err
		}
		g.BridgeMap = clean
		if err := s.checkMapSomewhere(ctx, g.EnvironmentIDs, clean); err != nil {
			return g, err
		}
	}
	if in.HostBridgeMaps != nil {
		g.HostBridgeMaps = map[string]map[string]string{}
		for env, raw := range in.HostBridgeMaps {
			if !containsString(g.EnvironmentIDs, env) {
				return g, fmt.Errorf("%w: a bridge map is named for a host that is not in the group", ErrBalanceInvalid)
			}
			clean, err := validBridgeMap(raw, "the bridge map for host "+env)
			if err != nil {
				return g, err
			}
			if len(clean) == 0 {
				continue
			}
			if have, known := s.hostBridges(ctx, env, true); known {
				for from, to := range clean {
					if !have[to] {
						return g, fmt.Errorf("%w: host %s has no bridge %s to map %s onto", ErrBalanceInvalid, env, to, from)
					}
				}
			}
			g.HostBridgeMaps[env] = clean
		}
	}
	for env := range g.HostBridgeMaps {
		if !containsString(g.EnvironmentIDs, env) {
			delete(g.HostBridgeMaps, env)
		}
	}
	return g, nil
}

// checkMapSomewhere refuses a group-wide map whose target bridge no answering host has.
func (s *Service) checkMapSomewhere(ctx context.Context, envs []string, names map[string]string) error {
	var answered []map[string]bool
	for _, env := range envs {
		if have, known := s.hostBridges(ctx, env, true); known {
			answered = append(answered, have)
		}
	}
	if len(answered) == 0 {
		return nil
	}
	for from, to := range names {
		found := false
		for _, have := range answered {
			found = found || have[to]
		}
		if !found {
			return fmt.Errorf("%w: no host of the group has a bridge %s to map %s onto", ErrBalanceInvalid, to, from)
		}
	}
	return nil
}

// saveGroupBridges replaces a group's bridge-map rows; environment_id is empty for the group-wide map.
func (s *Service) saveGroupBridges(ctx context.Context, g BalanceGroup) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_bridge_maps WHERE group_id = ?`, g.ID); err != nil {
		return fmt.Errorf("saving the group's bridge maps: %w", err)
	}
	insert := func(env string, names map[string]string) error {
		froms := make([]string, 0, len(names))
		for from := range names {
			froms = append(froms, from)
		}
		sort.Strings(froms)
		for _, from := range froms {
			if _, err := s.db.Exec(ctx, `
				INSERT INTO plugin_addon_kvm_balance_bridge_maps (group_id, environment_id, source_bridge, target_bridge)
				VALUES (?, ?, ?, ?)`, g.ID, env, from, names[from]); err != nil {
				return fmt.Errorf("saving the group's bridge maps: %w", err)
			}
		}
		return nil
	}
	if err := insert("", g.BridgeMap); err != nil {
		return err
	}
	envs := make([]string, 0, len(g.HostBridgeMaps))
	for env := range g.HostBridgeMaps {
		envs = append(envs, env)
	}
	sort.Strings(envs)
	for _, env := range envs {
		if err := insert(env, g.HostBridgeMaps[env]); err != nil {
			return err
		}
	}
	return nil
}

// attachGroupBridges reads every group's bridge-map rows and fills them into groups.
func (s *Service) attachGroupBridges(ctx context.Context, groups []BalanceGroup) error {
	if len(groups) == 0 {
		return nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT group_id, environment_id, source_bridge, target_bridge
		  FROM plugin_addon_kvm_balance_bridge_maps LIMIT ?`, maxRows)
	if err != nil {
		return fmt.Errorf("reading the groups' bridge maps: %w", err)
	}
	defer func() { _ = rows.Close() }()
	index := map[string]int{}
	for i, g := range groups {
		index[g.ID] = i
	}
	for rows.Next() {
		var groupID, env, from, to string
		if err := rows.Scan(&groupID, &env, &from, &to); err != nil {
			return fmt.Errorf("reading the groups' bridge maps: %w", err)
		}
		i, ok := index[groupID]
		if !ok {
			continue
		}
		if env == "" {
			if groups[i].BridgeMap == nil {
				groups[i].BridgeMap = map[string]string{}
			}
			groups[i].BridgeMap[from] = to
			continue
		}
		if groups[i].HostBridgeMaps == nil {
			groups[i].HostBridgeMaps = map[string]map[string]string{}
		}
		if groups[i].HostBridgeMaps[env] == nil {
			groups[i].HostBridgeMaps[env] = map[string]string{}
		}
		groups[i].HostBridgeMaps[env][from] = to
	}
	return rows.Err()
}
