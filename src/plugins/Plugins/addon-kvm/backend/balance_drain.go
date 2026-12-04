// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"sort"
)

// The host's maintenance mode drains this plugin's guests through the two routes its
// maintenance-drain capability names. The host calls them in-process as the requester and never
// reads this plugin's tables, so which guests exist, where they fit and how they move stay here.

// drainItem is one running guest as the host lists it: where it would go, or why it cannot.
type drainItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Movable bool   `json:"movable"`
	Target  string `json:"target,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// drainMoved is a guest that arrived on its target.
type drainMoved struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target"`
}

// drainFailed is a guest that stayed, with the reason shown to the operator verbatim.
type drainFailed struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// drainResult is what a drain reports.
type drainResult struct {
	Moved  []drainMoved  `json:"moved"`
	Failed []drainFailed `json:"failed"`
}

// drainReasons are the operator-facing words for each code, in English because the host shows
// the reason as given.
var drainReasons = map[string]string{
	balSkipNoRoom:        "no other host has room for it that also satisfies its placement rules",
	balSkipRuleConflict:  "its placement rules cannot all be satisfied",
	balSkipAffinitySplit: "it belongs to an affinity group whose guests are on different hosts",
	balSkipNotMovable:    "it cannot be migrated",
	balSkipNetwork:       "no other host has the bridge it uses",
	balGuestRecent:       "it was moved within the last hour",
	balGuestState:        "it is neither running nor stopped",
	"snapshots":          "it has snapshots; delete or merge them first",
	"devices":            "it has passed-through host devices",
	"tpm":                "it has a virtual TPM",
	"media":              "installer media is still attached; eject it first",
	"shares":             "it has host folder shares",
	"hostUnknown":        "the host's size is unknown, so nothing can be placed",
	"unknown":            "it could not be checked for migration",
}

func drainReason(code, detail string) string {
	if code == balSkipNetwork && detail != "" {
		return "no other host has the bridge it uses: " + detail
	}
	if detail != "" {
		if text, ok := drainReasons[detail]; ok {
			return text
		}
	}
	if text, ok := drainReasons[code]; ok {
		return text
	}
	return code
}

// drainScope gathers the hosts guests may be drained onto and the rules that bind them: the
// other hosts of every balancing group holding envID, or every host with guests when none does.
func (s *Service) drainScope(ctx context.Context, envID string) ([]string, []BalanceRule, balPools, error) {
	var pools balPools
	groups, err := s.ListBalanceGroups(ctx)
	if err != nil {
		return nil, nil, pools, err
	}
	envs := map[string]bool{envID: true}
	var rules []BalanceRule
	member := false
	for _, g := range groups {
		inGroup := false
		for _, id := range g.EnvironmentIDs {
			inGroup = inGroup || id == envID
		}
		if !inGroup {
			continue
		}
		member = true
		pools.merge(g)
		for _, id := range g.EnvironmentIDs {
			envs[id] = true
		}
		groupRules, err := s.BalanceRules(ctx, g.ID)
		if err != nil {
			return nil, nil, pools, err
		}
		rules = append(rules, groupRules...)
	}
	if !member {
		rows, err := s.db.Query(ctx, `SELECT DISTINCT environment_id FROM plugin_addon_kvm_vms WHERE is_template = 0 LIMIT ?`, maxRows)
		if err != nil {
			return nil, nil, pools, fmt.Errorf("listing hosts: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, nil, pools, fmt.Errorf("listing hosts: %w", err)
			}
			envs[id] = true
		}
		if err := rows.Err(); err != nil {
			return nil, nil, pools, err
		}
	}
	ids := make([]string, 0, len(envs))
	for id := range envs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, rules, pools, nil
}

// planDrain computes where every running guest on envID would go.
func (s *Service) planDrain(ctx context.Context, envID string, canTarget func(string) bool) (balPlan, balPools, error) {
	envs, rules, pools, err := s.drainScope(ctx, envID)
	if err != nil {
		return balPlan{}, pools, err
	}
	in, err := s.balanceInputs(ctx, envs, rules, pools)
	if err != nil {
		return balPlan{}, pools, err
	}
	for i := range in.hosts {
		if in.hosts[i].ID == envID || canTarget != nil && !canTarget(in.hosts[i].ID) {
			in.hosts[i].NoTarget = true
		}
	}
	cfg := balConfig{Threshold: 1, MinGain: balMinGain, MaxMoves: len(in.guests) + 1, CPUWeight: 0.5}
	return planEvacuation(cfg, in.hosts, in.guests, balRules(rules), envID), pools, nil
}

// DrainPlan lists the running guests on envID with a target or the reason each cannot move.
func (s *Service) DrainPlan(ctx context.Context, envID string, canTarget func(string) bool) ([]drainItem, error) {
	plan, _, err := s.planDrain(ctx, envID, canTarget)
	if err != nil {
		return nil, err
	}
	return s.drainItems(ctx, envID, plan)
}

func (s *Service) drainItems(ctx context.Context, envID string, plan balPlan) ([]drainItem, error) {
	vms, err := s.List(ctx, envID, false)
	if err != nil {
		return nil, err
	}
	moves := map[string]balMove{}
	for _, m := range plan.Moves {
		moves[m.GuestID] = m
	}
	skips := map[string]balSkip{}
	for _, k := range plan.Skipped {
		skips[k.GuestID] = k
	}
	items := []drainItem{}
	for _, vm := range vms {
		if !vm.Running() {
			continue
		}
		item := drainItem{ID: vm.ID, Name: vm.Name}
		if m, ok := moves[vm.ID]; ok {
			item.Movable, item.Target = true, s.envName(ctx, m.To)
		} else if k, ok := skips[vm.ID]; ok {
			item.Reason = drainReason(k.Reason, k.Detail)
		} else {
			item.Reason = drainReason("hostUnknown", "")
		}
		items = append(items, item)
	}
	return items, nil
}

// Drain live-migrates what DrainPlan says can move, one guest at a time, and reports each guest
// as moved or failed. A guest the plan could not place is reported failed with its reason.
func (s *Service) Drain(ctx context.Context, envID, actor string, canTarget func(string) bool) (drainResult, error) {
	plan, pools, err := s.planDrain(ctx, envID, canTarget)
	if err != nil {
		return drainResult{}, err
	}
	items, err := s.drainItems(ctx, envID, plan)
	if err != nil {
		return drainResult{}, err
	}
	result := drainResult{Moved: []drainMoved{}, Failed: []drainFailed{}}
	for _, item := range items {
		if !item.Movable {
			result.Failed = append(result.Failed, drainFailed{ID: item.ID, Name: item.Name, Reason: item.Reason})
		}
	}
	outcomes := s.executeMoves(ctx, "", balTriggerMaintenance, actor, plan.Moves, pools)
	done := map[string]bool{}
	for _, o := range outcomes {
		done[o.move.GuestID] = true
		if o.err != nil {
			result.Failed = append(result.Failed, drainFailed{ID: o.move.GuestID, Name: o.move.GuestName, Reason: hostErrorDetail(o.err)})
			continue
		}
		result.Moved = append(result.Moved, drainMoved{ID: o.move.GuestID, Name: o.move.GuestName, Target: s.envName(ctx, o.move.To)})
	}
	for _, m := range plan.Moves {
		if !done[m.GuestID] {
			result.Failed = append(result.Failed, drainFailed{ID: m.GuestID, Name: m.GuestName, Reason: "the drain was interrupted before this guest moved"})
		}
	}
	return result, nil
}
