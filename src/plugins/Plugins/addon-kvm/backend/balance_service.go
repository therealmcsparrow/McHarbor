// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// balHostCapTTL is how long a host's size is trusted; it changes only with hardware.
	balHostCapTTL = time.Hour
	// balHistoryWindow is how far back guest processor use is averaged.
	balHistoryWindow = 30 * time.Minute
	// balCooldown keeps a guest that just moved from being moved again, so two near-equal hosts
	// cannot trade the same guest back and forth.
	balCooldown = time.Hour
	// balMinGain is the least score improvement one move must buy.
	balMinGain = 0.5
	// balRunBudget bounds one background application of moves.
	balRunBudget = 12 * time.Hour
	// balPollInterval is how often a running migration is checked while a move waits for it.
	balPollInterval = 2 * time.Second
)

// Triggers recorded on a move.
const (
	balTriggerManual      = "manual"
	balTriggerAutomatic   = "automatic"
	balTriggerMaintenance = "maintenance"
	balTriggerApproved    = "approved"
)

// Codes a host or guest is left out for, as the page translates them.
const (
	balHostUnavailable = "host_unavailable"
	balHostNoMigrate   = "migrate_unsupported"
	balHostNoCapacity  = "capacity_unknown"
	balHostNoPool      = "no_pool"
	balGuestState      = "state"
	balGuestRecent     = "recently_moved"
	balGuestPool       = "no_pool"
)

// cachedHostCap is a host's size as last probed.
type cachedHostCap struct {
	threads int
	memMB   int64
	at      time.Time
	// bridges is the host's bridge set from the same probe; bridgesKnown is false for an entry
	// that carries none, which is then probed again before a plan trusts it.
	bridges      map[string]bool
	bridgesKnown bool
	// parents is the host's set of macvlan-capable links; parentsKnown is false for an agent that
	// does not report them, which keeps its macvlan guests on the "not verified" path.
	parents      map[string]bool
	parentsKnown bool
}

// withLinks fills the bridge and macvlan-parent sets from a probe.
func (c cachedHostCap) withLinks(probe probedCapability) cachedHostCap {
	c.bridges = make(map[string]bool, len(probe.Bridges))
	for _, name := range probe.Bridges {
		c.bridges[name] = true
	}
	c.bridgesKnown = true
	if probe.MacvlanKnown {
		c.parents = make(map[string]bool, len(probe.MacvlanParents))
		for _, name := range probe.MacvlanParents {
			c.parents[name] = true
		}
		c.parentsKnown = true
	}
	return c
}

// balHostView is one host as the page shows it.
type balHostView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CPUThreads int    `json:"cpuThreads"`
	MemoryMB   int64  `json:"memoryMb"`
	Eligible   bool   `json:"eligible"`
	NoTarget   bool   `json:"noTarget"`
	Reason     string `json:"reason,omitempty"`
}

// BalancePlanView is a group's plan with the hosts it was computed over.
type BalancePlanView struct {
	GroupID string        `json:"groupId"`
	Mode    string        `json:"mode"`
	Hosts   []balHostView `json:"hosts"`
	balPlan
	// NoHistory lists running guests with no processor history yet, which count as idle.
	NoHistory []string `json:"noHistory"`
}

// balInputs is everything the planner needs, with the names the answer shows.
type balInputs struct {
	hosts     []balHost
	guests    []balGuest
	noHistory []string
}

// hostCapacity returns a host's thread count and memory, probing when the cache is stale.
func (s *Service) hostCapacity(ctx context.Context, envID string) (int, int64, error) {
	s.hostCapMu.Lock()
	cached, ok := s.hostCaps[envID]
	s.hostCapMu.Unlock()
	if ok && time.Since(cached.at) < balHostCapTTL {
		return cached.threads, cached.memMB, nil
	}
	if s.rpc == nil {
		return 0, 0, ErrHostUnavailable
	}
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	probe, err := s.rpc.Probe(probeCtx, envID)
	if err != nil {
		return 0, 0, err
	}
	threads, memMB := probe.HostCPUs, probe.HostMemoryBytes/(1024*1024)
	if threads <= 0 || memMB <= 0 {
		return 0, 0, errors.New("the agent did not report the host's size")
	}
	s.hostCapMu.Lock()
	if s.hostCaps == nil {
		s.hostCaps = map[string]cachedHostCap{}
	}
	s.hostCaps[envID] = cachedHostCap{threads: threads, memMB: memMB, at: time.Now()}.withLinks(probe)
	s.hostCapMu.Unlock()
	return threads, memMB, nil
}

func (s *Service) envName(ctx context.Context, id string) string {
	if s.environments == nil {
		return id
	}
	return s.environments.Name(ctx, id)
}

// targetPool is the storage pool a guest moved onto envID lands in: the one most of that host's
// disks already use. The pool table is addon-compute's and unreadable here, so a host with no
// guest yet has none and cannot be a target.
func (s *Service) targetPool(ctx context.Context, envID string) (PoolRef, bool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT d.pool_id, d.pool_backend, d.pool_target, COUNT(*) AS uses
		  FROM plugin_addon_kvm_disks d
		  JOIN plugin_addon_kvm_vms v ON v.id = d.vm_id
		 WHERE v.environment_id = ? AND d.pool_id <> '' AND d.pool_backend <> '' AND d.pool_target <> ''
		 GROUP BY d.pool_id, d.pool_backend, d.pool_target
		 ORDER BY uses DESC, d.pool_id
		 LIMIT 1`, envID)
	if err != nil {
		return PoolRef{}, false, fmt.Errorf("reading the host's pools: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return PoolRef{}, false, rows.Err()
	}
	var ref PoolRef
	var uses int
	if err := rows.Scan(&ref.ID, &ref.Backend, &ref.Target, &uses); err != nil {
		return PoolRef{}, false, fmt.Errorf("reading the host's pools: %w", err)
	}
	return ref, true, nil
}

// balanceHosts sizes each environment and says whether it may take part.
func (s *Service) balanceHosts(ctx context.Context, envIDs []string, pools balPools) []balHost {
	out := make([]balHost, 0, len(envIDs))
	for _, id := range envIDs {
		h := balHost{ID: id, Name: s.envName(ctx, id), Eligible: true}
		switch {
		case s.rpc == nil:
			h.Eligible, h.Reason = false, balHostUnavailable
		default:
			if available, _ := s.rpc.Available(ctx, id); !available {
				h.Eligible, h.Reason = false, balHostUnavailable
			} else if !s.SupportsFeature(ctx, id, FeatureMigrateLive) {
				h.Eligible, h.Reason = false, balHostNoMigrate
			} else if threads, mem, err := s.hostCapacity(ctx, id); err != nil {
				h.Eligible, h.Reason = false, balHostNoCapacity
			} else {
				h.CPUThreads, h.MemoryMB = threads, mem
			}
		}
		if h.Eligible {
			if _, found, err := s.poolForHost(ctx, id, pools); err != nil || !found {
				h.NoTarget, h.Reason = true, balHostNoPool
			}
			if bridges, known := s.hostBridges(ctx, id, false); known {
				h.Networks = bridges
			}
			if parents, known := s.hostParents(ctx, id, false); known {
				h.Parents = parents
			}
			h.NetMap = pools.Bridges.forHost(id)
		}
		out = append(out, h)
	}
	return out
}

// recentCPU averages each guest's processor use over the history window, in host threads.
func (s *Service) recentCPU(ctx context.Context, envIDs []string) (map[string]float64, error) {
	if len(envIDs) == 0 {
		return map[string]float64{}, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(envIDs)), ",")
	args := []any{time.Now().Add(-balHistoryWindow).UTC().Format(time.RFC3339)}
	for _, id := range envIDs {
		args = append(args, id)
	}
	args = append(args, maxRows)
	rows, err := s.db.Query(ctx, `
		SELECT vm_id, AVG(cpu_percent)
		  FROM plugin_addon_kvm_vm_metrics
		 WHERE sampled_at >= ? AND environment_id IN (`+marks+`)
		 GROUP BY vm_id
		 LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("reading guest processor history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]float64{}
	for rows.Next() {
		var id string
		var avg float64
		if err := rows.Scan(&id, &avg); err != nil {
			return nil, fmt.Errorf("reading guest processor history: %w", err)
		}
		out[id] = avg / 100
	}
	return out, rows.Err()
}

// recentlyMoved lists guests with a move newer than the cooldown.
func (s *Service) recentlyMoved(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT vm_id FROM plugin_addon_kvm_balance_moves
		 WHERE created_at >= ? AND status <> ? LIMIT ?`,
		time.Now().Add(-balCooldown).UTC().Format(time.RFC3339), balMoveFailed, maxRows)
	if err != nil {
		return nil, fmt.Errorf("reading recent balancing moves: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading recent balancing moves: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// blockerCode turns a migration refusal into the short code the planner carries.
func blockerCode(err error) string {
	switch {
	case errors.Is(err, ErrMigrateSnapshots):
		return "snapshots"
	case errors.Is(err, ErrMigrateDevices):
		return "devices"
	case errors.Is(err, ErrMigrateTPM):
		return "tpm"
	case errors.Is(err, ErrMigrateMedia):
		return "media"
	case errors.Is(err, ErrMigrateShares):
		return "shares"
	}
	return "unknown"
}

// balanceInputs reads hosts and guests for the environments and the guests the rules name.
func (s *Service) balanceInputs(ctx context.Context, envIDs []string, rules []BalanceRule, pools balPools) (balInputs, error) {
	in := balInputs{hosts: s.balanceHosts(ctx, envIDs, pools)}
	inRule := map[string]bool{}
	for _, r := range rules {
		for _, id := range r.VMIDs {
			inRule[id] = true
		}
	}
	cpu, err := s.recentCPU(ctx, envIDs)
	if err != nil {
		return in, err
	}
	recent, err := s.recentlyMoved(ctx)
	if err != nil {
		return in, err
	}
	for _, host := range in.hosts {
		if !host.Eligible {
			continue
		}
		vms, err := s.List(ctx, host.ID, false)
		if err != nil {
			return in, err
		}
		for _, listed := range vms {
			if !listed.Running() && !inRule[listed.ID] {
				continue
			}
			g := balGuest{
				ID: listed.ID, Name: listed.Name, HostID: host.ID, VCPUs: listed.VCPUs,
				MemoryMB: listed.MemoryMB, Running: listed.Running(), Movable: true,
			}
			if usage, ok := cpu[listed.ID]; ok {
				g.CPUUsage = usage
			} else if g.Running {
				in.noHistory = append(in.noHistory, listed.Name)
			}
			g.Movable, g.Reason, g.Networks, g.Unverified = s.guestMovable(ctx, listed, recent[listed.ID])
			in.guests = append(in.guests, g)
		}
	}
	return in, nil
}

// guestMovable says whether a guest may be migrated, and why not as a code, with the bridges
// its interfaces attach to so the planner can check a target has them.
func (s *Service) guestMovable(ctx context.Context, listed VM, recent bool) (bool, string, []string, []string) {
	if recent {
		return false, balGuestRecent, nil, nil
	}
	if listed.State != StateRunning && listed.State != StateStopped {
		return false, balGuestState, nil, nil
	}
	vm, err := s.Get(ctx, listed.ID)
	if err != nil {
		return false, "unknown", nil, nil
	}
	nets, unverified := guestNetworks(vm.NICs), guestUnverified(vm.NICs)
	shares, err := s.listShares(ctx, vm.ID)
	if err != nil {
		return false, "unknown", nets, unverified
	}
	if err := guestBoundBlocker(vm, len(shares)); err != nil {
		return false, blockerCode(err), nets, unverified
	}
	return true, "", nets, unverified
}

func balRules(rules []BalanceRule) []balRule {
	out := make([]balRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, balRule{ID: r.ID, Name: r.Name, Kind: r.Kind, GuestIDs: r.VMIDs})
	}
	return out
}

func balConfigOf(g BalanceGroup) balConfig {
	return balConfig{
		Threshold: g.ImbalanceThreshold, MinGain: balMinGain, MaxMoves: g.MaxMoves,
		CPUWeight: float64(g.CPUWeightPct) / 100,
	}
}

func hostViews(hosts []balHost) []balHostView {
	out := make([]balHostView, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, balHostView{ID: h.ID, Name: h.Name, CPUThreads: h.CPUThreads, MemoryMB: h.MemoryMB,
			Eligible: h.Eligible, NoTarget: h.NoTarget, Reason: h.Reason})
	}
	return out
}

// PlanBalance computes the moves a group would make now. It changes nothing.
func (s *Service) PlanBalance(ctx context.Context, g BalanceGroup) (BalancePlanView, error) {
	rules, err := s.BalanceRules(ctx, g.ID)
	if err != nil {
		return BalancePlanView{}, err
	}
	in, err := s.balanceInputs(ctx, g.EnvironmentIDs, rules, g.pools())
	if err != nil {
		return BalancePlanView{}, err
	}
	plan := planBalance(balConfigOf(g), in.hosts, in.guests, balRules(rules))
	sort.Strings(in.noHistory)
	if in.noHistory == nil {
		in.noHistory = []string{}
	}
	return BalancePlanView{GroupID: g.ID, Mode: g.Mode, Hosts: hostViews(in.hosts), balPlan: plan, NoHistory: in.noHistory}, nil
}

// ApplyMoveRef names one move an operator approved: the guest and where it goes.
type ApplyMoveRef struct {
	VMID string `json:"vmId"`
	To   string `json:"to"`
}

// BalanceApplyResult says which approved moves were accepted and which no longer match the plan.
type BalanceApplyResult struct {
	Accepted []balMove      `json:"accepted"`
	Stale    []ApplyMoveRef `json:"stale"`
	// ProposalID is set when the group requires approval: the moves wait in the host's approvals
	// queue under this id and nothing has run yet.
	ProposalID string `json:"proposalId,omitempty"`
}

// ApplyBalance runs the approved moves that still match a fresh plan, in the background. An
// approval is for what the operator saw, so a move the plan no longer proposes is refused. A
// group that requires approval holds the moves as a proposal in the host's queue instead.
func (s *Service) ApplyBalance(ctx context.Context, g BalanceGroup, userID string, approved []ApplyMoveRef, all bool) (BalanceApplyResult, error) {
	if g.RequireApproval {
		return s.proposeApply(ctx, g, userID, approved, all)
	}
	return s.applyBalance(ctx, g, userID, balTriggerManual, approved, all)
}

// matchApproved keeps the approved moves a fresh plan still proposes and reports the rest as stale.
func matchApproved(view BalancePlanView, approved []ApplyMoveRef, all bool) BalanceApplyResult {
	result := BalanceApplyResult{Accepted: []balMove{}, Stale: []ApplyMoveRef{}}
	if all {
		approved = approved[:0:0]
		for _, m := range view.Moves {
			approved = append(approved, ApplyMoveRef{VMID: m.GuestID, To: m.To})
		}
	}
	for _, ref := range approved {
		found := false
		for _, m := range view.Moves {
			if m.GuestID == ref.VMID && m.To == ref.To {
				result.Accepted = append(result.Accepted, m)
				found = true
			}
		}
		if !found {
			result.Stale = append(result.Stale, ref)
		}
	}
	return result
}

// applyBalance is ApplyBalance without the approval gate, which a verdict from the host's queue
// has already passed; trigger records why the moves ran.
func (s *Service) applyBalance(ctx context.Context, g BalanceGroup, userID, trigger string, approved []ApplyMoveRef, all bool) (BalanceApplyResult, error) {
	if g.Mode == balModeRecommend {
		return BalanceApplyResult{}, ErrBalanceRecommendOnly
	}
	if _, busy := s.balanceBusy.LoadOrStore(g.ID, true); busy {
		return BalanceApplyResult{}, ErrBalanceBusy
	}
	release := true
	defer func() {
		if release {
			s.balanceBusy.Delete(g.ID)
		}
	}()
	view, err := s.PlanBalance(ctx, g)
	if err != nil {
		return BalanceApplyResult{}, err
	}
	result := matchApproved(view, approved, all)
	if len(result.Accepted) == 0 {
		return result, nil
	}
	moves := result.Accepted
	release = false
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), balRunBudget)
	// goroutine lifecycle: bounded by balRunBudget; the busy mark is cleared when it ends.
	go func() {
		defer cancel()
		defer s.balanceBusy.Delete(g.ID)
		s.executeMoves(runCtx, g.ID, trigger, userID, moves, g.pools())
	}()
	return result, nil
}

// balOutcome is how one move ended.
type balOutcome struct {
	move balMove
	err  error
}

// executeMoves migrates each move in turn, waiting for one to finish before the next so live
// migrations never compete for the same link, and records each as a row of the history.
func (s *Service) executeMoves(ctx context.Context, groupID, trigger, actor string, moves []balMove, pools balPools) []balOutcome {
	out := make([]balOutcome, 0, len(moves))
	for _, m := range moves {
		rowID, err := s.recordBalanceMove(ctx, BalanceMove{
			GroupID: groupID, VMID: m.GuestID, VMName: m.GuestName, From: m.From, To: m.To, Trigger: trigger,
			Reason: m.Reason, Status: balMoveRunning, ScoreBefore: m.Before, ScoreAfter: m.After,
		}, actor)
		if err != nil {
			s.logger.Warn("kvm: could not record a balancing move", "vm", m.GuestID, "error", err)
		}
		runErr := s.runMove(ctx, m, pools)
		status, detail := balMoveCompleted, ""
		if runErr != nil {
			status, detail = balMoveFailed, runErr.Error()
			s.logger.Warn("kvm: a balancing move failed", "vm", m.GuestID, "from", m.From, "to", m.To, "error", runErr)
		}
		if rowID != "" {
			s.finishBalanceMove(context.WithoutCancel(ctx), rowID, status, detail)
		}
		s.recordAudit("plugin.kvm.balance.move", map[string]any{
			"vmId": m.GuestID, "name": m.GuestName, "from": m.From, "to": m.To,
			"trigger": trigger, "status": status, "actor": actor,
		})
		out = append(out, balOutcome{move: m, err: runErr})
		if ctx.Err() != nil {
			break
		}
	}
	return out
}

// runMove migrates one guest and returns why it did not arrive, if it did not.
func (s *Service) runMove(ctx context.Context, m balMove, pools balPools) error {
	pool, found, err := s.poolForHost(ctx, m.To, pools)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: the target host has no known storage pool", ErrBalanceInvalid)
	}
	nics, missing := s.rehomeForTarget(ctx, m.GuestID, m.To, pools)
	if len(missing) > 0 {
		return fmt.Errorf("%w: the target host has no bridge %s that the guest uses", ErrBalanceInvalid, strings.Join(missing, ", "))
	}
	req := MigrateRequest{
		TargetEnvironmentID: m.To, TargetPoolID: pool.ID, TargetPoolBackend: pool.Backend,
		TargetPoolTarget: pool.Target, Live: m.Live, NICs: nics,
	}
	mover := s.moveGuest
	if mover == nil {
		mover = s.migrateAndWait
	}
	status, err := mover(ctx, m.GuestID, req)
	if err != nil {
		return err
	}
	if status.State != MigrationCompleted {
		if status.Error != "" {
			return errors.New(status.Error)
		}
		return fmt.Errorf("the migration ended as %q", status.State)
	}
	return nil
}

// migrateAndWait starts a migration and polls until it leaves the running state.
func (s *Service) migrateAndWait(ctx context.Context, vmID string, req MigrateRequest) (MigrationStatus, error) {
	started, err := s.Migrate(ctx, vmID, req)
	if err != nil {
		return MigrationStatus{}, err
	}
	for {
		if status, ok := s.MigrationStatus(vmID); ok && status.ID == started.ID && status.State != MigrationRunning {
			return status, nil
		}
		select {
		case <-ctx.Done():
			return MigrationStatus{}, ctx.Err()
		case <-time.After(balPollInterval):
		}
	}
}

// RunAutomatic evaluates one automatic group and applies what its plan proposes.
func (s *Service) RunAutomatic(ctx context.Context, g BalanceGroup) error {
	if _, busy := s.balanceBusy.LoadOrStore(g.ID, true); busy {
		return ErrBalanceBusy
	}
	defer s.balanceBusy.Delete(g.ID)
	view, err := s.PlanBalance(ctx, g)
	if err != nil {
		s.markBalanceRun(ctx, g, err)
		return err
	}
	if g.RequireApproval {
		err := s.proposeAutomatic(ctx, g, view)
		s.markBalanceRun(ctx, g, err)
		return err
	}
	var failed error
	for _, o := range s.executeMoves(ctx, g.ID, balTriggerAutomatic, "", view.Moves, g.pools()) {
		if o.err != nil && failed == nil {
			failed = o.err
		}
	}
	s.markBalanceRun(ctx, g, failed)
	s.recordAudit("plugin.kvm.balance.auto_run", map[string]any{
		"groupId": g.ID, "name": g.Name, "moves": len(view.Moves), "scoreBefore": view.Before, "scoreAfter": view.After,
	})
	return failed
}

// dueBalanceGroups lists the automatic groups whose window has opened.
func (s *Service) dueBalanceGroups(ctx context.Context, now time.Time) ([]BalanceGroup, error) {
	groups, err := s.scanBalanceGroups(ctx, "WHERE mode = ? AND enabled = 1", balModeAutomatic)
	if err != nil {
		return nil, err
	}
	var due []BalanceGroup
	for _, g := range groups {
		if g.NextRunAt != nil && !g.NextRunAt.After(now) {
			due = append(due, g)
		}
	}
	return due, nil
}
