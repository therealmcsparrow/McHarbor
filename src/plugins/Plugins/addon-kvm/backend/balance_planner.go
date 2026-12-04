// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"math"
	"sort"
	"strings"
)

// The balance planner is pure: it takes a snapshot of hosts, guests and placement rules and
// returns the moves that would even the hosts out. It never talks to an agent or a database,
// which is what lets a property test hammer it with random clusters.

// Rule kinds a placement rule may take.
const (
	balKindAffinity = "affinity"
	balKindAnti     = "anti_affinity"
)

// Reasons a move is recommended, and the codes a guest is left where it is for.
const (
	balReasonBalance     = "balance"
	balReasonAnti        = "anti_affinity"
	balReasonMaintenance = "maintenance"

	balSkipNoRoom        = "no_room"
	balSkipRuleConflict  = "rule_conflict"
	balSkipAffinitySplit = "affinity_split"
	balSkipNotMovable    = "not_movable"
	balSkipNetwork       = "network_missing"
)

const (
	// balReserveFraction and balReserveFloorMB keep memory back for the host itself; they match
	// the reserve the create dialog applies, so the two agree on what "full" means.
	balReserveFraction = 0.15
	balReserveFloorMB  = 2048
)

// balHost is one host as the planner sees it.
type balHost struct {
	ID         string
	Name       string
	CPUThreads int
	MemoryMB   int64
	// Eligible is false for a host that is offline, cannot live-migrate or has no known pool;
	// it is left out of the score and is never a target.
	Eligible bool
	Reason   string
	// NoTarget keeps a host in the score but never lands a guest on it: it has no known storage
	// pool, or it is the one being drained.
	NoTarget bool
	// Networks is the set of bridges the host has. nil means the host could not be asked, in
	// which case no guest is held back for a missing bridge; an empty set means it has none.
	Networks map[string]bool
	// NetMap renames a guest's bridge on this host (guest bridge to this host's bridge), for a
	// group whose hosts call the same network by different names.
	NetMap map[string]string
	// Parents is the set of links a macvlan interface can stack on. nil means the host could not
	// report them (an older agent, or no answer), so a macvlan guest is moved unverified.
	Parents map[string]bool
}

// balGuest is one guest as the planner sees it.
type balGuest struct {
	ID       string
	Name     string
	HostID   string
	VCPUs    int
	MemoryMB int64
	// CPUUsage is the guest's recent average in host threads, so 150% of one thread is 1.5.
	CPUUsage float64
	Running  bool
	// Movable is false when the guest is tied to its host; Reason says why, as a code.
	Movable bool
	Reason  string
	// Networks lists the bridges the guest's interfaces attach to; a target must have every one.
	Networks []string
	// Unverified lists the host links its macvlan interfaces stack on. A target that reports its
	// parents must have each one; a target that cannot report them carries the list onto the move
	// so the plan can say they were not checked.
	Unverified []string
}

// balRule is one placement rule over a set of guests.
type balRule struct {
	ID       string
	Name     string
	Kind     string
	GuestIDs []string
}

// balConfig tunes one planning pass.
type balConfig struct {
	// Threshold is the imbalance score below which no balancing move is proposed.
	Threshold float64
	// MinGain is the least score improvement a single move must buy.
	MinGain float64
	// MaxMoves caps how many guests one plan moves.
	MaxMoves int
	// CPUWeight is the share of a host's load that comes from processor use, the rest being memory.
	CPUWeight float64
}

// balMove is one recommended migration with its predicted effect.
type balMove struct {
	GuestID   string  `json:"vmId"`
	GuestName string  `json:"vmName"`
	From      string  `json:"from"`
	To        string  `json:"to"`
	Live      bool    `json:"live"`
	Reason    string  `json:"reason"`
	Before    float64 `json:"scoreBefore"`
	After     float64 `json:"scoreAfter"`
	// Unverified names the host links of the guest's macvlan interfaces, which were not checked
	// against the target.
	Unverified []string `json:"unverified,omitempty"`
}

// balSkip is a guest the plan left where it is, with the code that says why.
type balSkip struct {
	GuestID   string `json:"vmId"`
	GuestName string `json:"vmName"`
	Reason    string `json:"reason"`
	Detail    string `json:"detail,omitempty"`
}

// balViolation is a placement rule the current layout breaks.
type balViolation struct {
	RuleID   string   `json:"ruleId"`
	RuleName string   `json:"ruleName"`
	Kind     string   `json:"kind"`
	HostID   string   `json:"hostId,omitempty"`
	GuestIDs []string `json:"vmIds"`
}

// balHostLoad is a host's load before and after the plan.
type balHostLoad struct {
	HostID     string  `json:"hostId"`
	CPUPercent float64 `json:"cpuPercent"`
	MemPercent float64 `json:"memoryPercent"`
	Load       float64 `json:"load"`
}

// balPlan is the planner's whole answer.
type balPlan struct {
	Before      float64        `json:"scoreBefore"`
	After       float64        `json:"scoreAfter"`
	Moves       []balMove      `json:"moves"`
	Skipped     []balSkip      `json:"skipped"`
	Violations  []balViolation `json:"violations"`
	HostsBefore []balHostLoad  `json:"hostsBefore"`
	HostsAfter  []balHostLoad  `json:"hostsAfter"`
}

// balUnit is the set of guests that must move together: one guest, or an affinity group.
type balUnit struct {
	members []*balGuest
	mem     int64
	cpu     float64
	// pinned is set with a reason code when the unit cannot be moved at all.
	pinned string
}

// balState is the mutable working copy a plan is built on.
type balState struct {
	cfg     balConfig
	hosts   map[string]*balHost
	hostIDs []string
	guests  map[string]*balGuest
	rules   []balRule
	units   []*balUnit
	unitOf  map[string]*balUnit
	memUsed map[string]int64
	cpuUsed map[string]float64
}

// newBalState builds the working copy. Guests on a host that is not Eligible are dropped: the
// planner cannot move them and they would only distort the score.
func newBalState(cfg balConfig, hosts []balHost, guests []balGuest, rules []balRule) *balState {
	st := &balState{
		cfg:     cfg,
		hosts:   map[string]*balHost{},
		guests:  map[string]*balGuest{},
		unitOf:  map[string]*balUnit{},
		memUsed: map[string]int64{},
		cpuUsed: map[string]float64{},
	}
	for i := range hosts {
		h := hosts[i]
		if !h.Eligible || h.CPUThreads <= 0 || h.MemoryMB <= 0 {
			continue
		}
		st.hosts[h.ID] = &h
		st.hostIDs = append(st.hostIDs, h.ID)
	}
	sort.Strings(st.hostIDs)
	ids := make([]string, 0, len(guests))
	byID := map[string]balGuest{}
	for _, g := range guests {
		if _, ok := st.hosts[g.HostID]; !ok {
			continue
		}
		byID[g.ID] = g
		ids = append(ids, g.ID)
	}
	sort.Strings(ids)
	for _, id := range ids {
		g := byID[id]
		st.guests[id] = &g
		if g.Running {
			st.memUsed[g.HostID] += g.MemoryMB
			st.cpuUsed[g.HostID] += g.CPUUsage
		}
	}
	for _, r := range rules {
		kept := balRule{ID: r.ID, Name: r.Name, Kind: r.Kind}
		for _, id := range r.GuestIDs {
			if _, ok := st.guests[id]; ok {
				kept.GuestIDs = append(kept.GuestIDs, id)
			}
		}
		if len(kept.GuestIDs) >= 2 {
			st.rules = append(st.rules, kept)
		}
	}
	st.buildUnits(ids)
	return st
}

// buildUnits joins guests tied by an affinity rule into one unit, so they only ever move together.
func (st *balState) buildUnits(ids []string) {
	parent := map[string]string{}
	for _, id := range ids {
		parent[id] = id
	}
	var find func(string) string
	find = func(id string) string {
		for parent[id] != id {
			parent[id] = parent[parent[id]]
			id = parent[id]
		}
		return id
	}
	for _, r := range st.rules {
		if r.Kind != balKindAffinity {
			continue
		}
		root := find(r.GuestIDs[0])
		for _, id := range r.GuestIDs[1:] {
			if other := find(id); other != root {
				parent[other] = root
			}
		}
	}
	byRoot := map[string]*balUnit{}
	for _, id := range ids {
		root := find(id)
		u := byRoot[root]
		if u == nil {
			u = &balUnit{}
			byRoot[root] = u
			st.units = append(st.units, u)
		}
		g := st.guests[id]
		u.members = append(u.members, g)
		st.unitOf[id] = u
	}
	for _, u := range st.units {
		st.refreshUnit(u)
	}
}

// refreshUnit recomputes a unit's totals and whether it may move at all.
func (st *balState) refreshUnit(u *balUnit) {
	u.mem, u.cpu, u.pinned = 0, 0, ""
	host := u.members[0].HostID
	for _, g := range u.members {
		if g.Running {
			u.mem += g.MemoryMB
			u.cpu += g.CPUUsage
		}
		if g.HostID != host && u.pinned == "" {
			u.pinned = balSkipAffinitySplit
		}
		if !g.Movable && u.pinned == "" {
			u.pinned = balSkipNotMovable
		}
	}
	if u.pinned == "" && st.unitConflicts(u) {
		u.pinned = balSkipRuleConflict
	}
}

// unitConflicts reports whether two members of one unit are in an anti-affinity rule together,
// which no placement can satisfy.
func (st *balState) unitConflicts(u *balUnit) bool {
	in := map[string]bool{}
	for _, g := range u.members {
		in[g.ID] = true
	}
	for _, r := range st.rules {
		if r.Kind != balKindAnti {
			continue
		}
		count := 0
		for _, id := range r.GuestIDs {
			if in[id] {
				count++
			}
		}
		if count > 1 {
			return true
		}
	}
	return false
}

// memCap is the memory a host may hand to guests once its own reserve is held back.
func memCap(h *balHost) int64 {
	reserve := int64(float64(h.MemoryMB) * balReserveFraction)
	if reserve < balReserveFloorMB {
		reserve = balReserveFloorMB
	}
	if reserve >= h.MemoryMB {
		return 0
	}
	return h.MemoryMB - reserve
}

// load is a host's blended utilisation: the weighted mean of processor and memory use.
func (st *balState) load(id string, mem int64, cpu float64) float64 {
	h := st.hosts[id]
	w := st.cfg.CPUWeight
	return w*(cpu/float64(h.CPUThreads)) + (1-w)*(float64(mem)/float64(h.MemoryMB))
}

// score is the imbalance: the standard deviation of host load, in percentage points.
func (st *balState) score() float64 {
	return st.scoreWith("", "", 0, 0)
}

// scoreWith is score as it would be if a unit of mem and cpu moved from one host to another.
func (st *balState) scoreWith(from, to string, mem int64, cpu float64) float64 {
	n := len(st.hostIDs)
	if n < 2 {
		return 0
	}
	loads := make([]float64, n)
	sum := 0.0
	for i, id := range st.hostIDs {
		m, c := st.memUsed[id], st.cpuUsed[id]
		switch id {
		case from:
			m, c = m-mem, c-cpu
		case to:
			m, c = m+mem, c+cpu
		}
		loads[i] = st.load(id, m, c)
		sum += loads[i]
	}
	mean := sum / float64(n)
	variance := 0.0
	for _, l := range loads {
		variance += (l - mean) * (l - mean)
	}
	return math.Sqrt(variance/float64(n)) * 100
}

// missingNetworks lists the bridges a unit's guests use that host does not have, sorted. It is
// empty when the host's bridges are unknown, because an unanswered question must not pin a guest.
func (st *balState) missingNetworks(u *balUnit, host string) []string {
	h := st.hosts[host]
	if h == nil || (h.Networks == nil && h.Parents == nil) {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, g := range u.members {
		if h.Networks != nil {
			for _, n := range g.Networks {
				want := resolveBridge(h.NetMap, n)
				if !h.Networks[want] && !seen[n] {
					seen[n] = true
					out = append(out, bridgeLabel(n, want))
				}
			}
		}
		if h.Parents != nil {
			for _, p := range g.Unverified {
				if label := p + " (macvlan)"; !h.Parents[p] && !seen[label] {
					seen[label] = true
					out = append(out, label)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// networkBlock reports whether a unit has somewhere to go on capacity grounds but every
// candidate host lacks a bridge it uses, and names the bridges missing on the closest candidate.
func (st *balState) networkBlock(u *balUnit) ([]string, bool) {
	from := u.members[0].HostID
	var best []string
	candidates := 0
	for _, t := range st.hostIDs {
		if t == from || st.hosts[t].NoTarget {
			continue
		}
		candidates++
		missing := st.missingNetworks(u, t)
		if len(missing) == 0 {
			return nil, false
		}
		if best == nil || len(missing) < len(best) {
			best = missing
		}
	}
	return best, candidates > 0
}

// fits reports whether a unit can land on a host without overfilling it or leaving a guest
// without a bridge. A unit that adds no load always fits the capacity test, so a stopped guest is
// never refused for a host that was already full.
func (st *balState) fits(u *balUnit, host string) bool {
	h := st.hosts[host]
	if h == nil || len(st.missingNetworks(u, host)) > 0 {
		return false
	}
	if u.mem > 0 && st.memUsed[host]+u.mem > memCap(h) {
		return false
	}
	if u.cpu > 0 && st.cpuUsed[host]+u.cpu > float64(h.CPUThreads) {
		return false
	}
	return true
}

// violates reports whether moving a unit onto a host would put it beside a guest it must not
// share a host with.
func (st *balState) violates(u *balUnit, host string) bool {
	in := map[string]bool{}
	for _, g := range u.members {
		in[g.ID] = true
	}
	for _, r := range st.rules {
		if r.Kind != balKindAnti {
			continue
		}
		touches := false
		for _, id := range r.GuestIDs {
			if in[id] {
				touches = true
			}
		}
		if !touches {
			continue
		}
		for _, id := range r.GuestIDs {
			if !in[id] && st.guests[id].HostID == host {
				return true
			}
		}
	}
	return false
}

// place moves a unit to a host in the working copy.
func (st *balState) place(u *balUnit, host string) {
	from := u.members[0].HostID
	st.memUsed[from] -= u.mem
	st.cpuUsed[from] -= u.cpu
	st.memUsed[host] += u.mem
	st.cpuUsed[host] += u.cpu
	for _, g := range u.members {
		g.HostID = host
	}
}

// violations lists every rule the current layout breaks.
func (st *balState) violations() []balViolation {
	out := []balViolation{}
	for _, r := range st.rules {
		switch r.Kind {
		case balKindAnti:
			byHost := map[string][]string{}
			for _, id := range r.GuestIDs {
				h := st.guests[id].HostID
				byHost[h] = append(byHost[h], id)
			}
			hosts := make([]string, 0, len(byHost))
			for h := range byHost {
				hosts = append(hosts, h)
			}
			sort.Strings(hosts)
			for _, h := range hosts {
				if len(byHost[h]) > 1 {
					out = append(out, balViolation{RuleID: r.ID, RuleName: r.Name, Kind: r.Kind, HostID: h, GuestIDs: byHost[h]})
				}
			}
		case balKindAffinity:
			seen := map[string]bool{}
			for _, id := range r.GuestIDs {
				seen[st.guests[id].HostID] = true
			}
			if len(seen) > 1 {
				out = append(out, balViolation{RuleID: r.ID, RuleName: r.Name, Kind: r.Kind, GuestIDs: r.GuestIDs})
			}
		}
	}
	return out
}

// hostLoads reports each eligible host's utilisation.
func (st *balState) hostLoads() []balHostLoad {
	out := make([]balHostLoad, 0, len(st.hostIDs))
	for _, id := range st.hostIDs {
		h := st.hosts[id]
		cpu := st.cpuUsed[id] / float64(h.CPUThreads) * 100
		mem := float64(st.memUsed[id]) / float64(h.MemoryMB) * 100
		out = append(out, balHostLoad{HostID: id, CPUPercent: cpu, MemPercent: mem, Load: st.load(id, st.memUsed[id], st.cpuUsed[id]) * 100})
	}
	return out
}

// bestTarget picks the host a unit lands on with the lowest resulting score, or "" when none
// fits and satisfies the rules. Ties go to the host with the smallest id so plans are stable.
func (st *balState) bestTarget(u *balUnit) (string, float64) {
	from := u.members[0].HostID
	best, bestScore := "", math.Inf(1)
	for _, t := range st.hostIDs {
		if t == from || st.hosts[t].NoTarget || !st.fits(u, t) || st.violates(u, t) {
			continue
		}
		if s := st.scoreWith(from, t, u.mem, u.cpu); s < bestScore-1e-9 {
			best, bestScore = t, s
		}
	}
	return best, bestScore
}

// emit records a unit move and applies it to the working copy.
func (st *balState) emit(plan *balPlan, u *balUnit, to, reason string, before, after float64) {
	from := u.members[0].HostID
	h := st.hosts[to]
	verified := h != nil && h.Parents != nil
	for _, g := range u.members {
		var unverified []string
		if !verified {
			unverified = g.Unverified
		}
		plan.Moves = append(plan.Moves, balMove{
			GuestID: g.ID, GuestName: g.Name, From: from, To: to,
			Live: g.Running, Reason: reason, Before: before, After: after, Unverified: unverified,
		})
	}
	st.place(u, to)
}

// planBalance builds the recommended moves for one group. Rule repairs come first and are the
// only moves allowed to raise the score; every balancing move after them must lower it.
func planBalance(cfg balConfig, hosts []balHost, guests []balGuest, rules []balRule) balPlan {
	st := newBalState(cfg, hosts, guests, rules)
	plan := balPlan{Moves: []balMove{}, Skipped: []balSkip{}}
	plan.Before = st.score()
	plan.HostsBefore = st.hostLoads()
	plan.Violations = st.violations()

	st.repairAnti(&plan)
	if st.score() >= cfg.Threshold {
		st.balance(&plan)
	}
	plan.After = st.score()
	plan.HostsAfter = st.hostLoads()
	plan.Skipped = st.skipped(&plan)
	return plan
}

// repairAnti separates guests an anti-affinity rule says must not share a host.
func (st *balState) repairAnti(plan *balPlan) {
	for progress := true; progress && len(plan.Moves) < st.cfg.MaxMoves; {
		progress = false
		for _, v := range st.violations() {
			if v.Kind != balKindAnti {
				continue
			}
			var bestUnit *balUnit
			bestHost, bestScore := "", math.Inf(1)
			for _, id := range v.GuestIDs[1:] {
				u := st.unitOf[id]
				if u.pinned != "" || len(plan.Moves)+len(u.members) > st.cfg.MaxMoves {
					continue
				}
				if t, s := st.bestTarget(u); t != "" && s < bestScore {
					bestUnit, bestHost, bestScore = u, t, s
				}
			}
			if bestUnit == nil {
				continue
			}
			before := st.score()
			st.emit(plan, bestUnit, bestHost, balReasonAnti, before, bestScore)
			progress = true
			break
		}
	}
}

// balance moves units one at a time, always the one that lowers the imbalance most, and stops
// when no move gains at least MinGain or the move budget is spent.
func (st *balState) balance(plan *balPlan) {
	for len(plan.Moves) < st.cfg.MaxMoves {
		cur := st.score()
		var bestUnit *balUnit
		bestHost, bestScore := "", cur-st.cfg.MinGain
		for _, u := range st.units {
			if u.pinned != "" || u.mem == 0 && u.cpu == 0 || len(plan.Moves)+len(u.members) > st.cfg.MaxMoves {
				continue
			}
			if t, s := st.bestTarget(u); t != "" && s < bestScore-1e-9 {
				bestUnit, bestHost, bestScore = u, t, s
			}
		}
		if bestUnit == nil {
			return
		}
		st.emit(plan, bestUnit, bestHost, balReasonBalance, cur, bestScore)
	}
}

// skipped explains every guest the plan did not move that the planner would have liked to.
func (st *balState) skipped(plan *balPlan) []balSkip {
	moved := map[string]bool{}
	for _, m := range plan.Moves {
		moved[m.GuestID] = true
	}
	out := []balSkip{}
	for _, u := range st.units {
		if u.pinned == "" {
			if missing, blocked := st.networkBlock(u); blocked {
				for _, g := range u.members {
					if !moved[g.ID] {
						out = append(out, balSkip{GuestID: g.ID, GuestName: g.Name, Reason: balSkipNetwork, Detail: strings.Join(missing, ", ")})
					}
				}
			}
			continue
		}
		for _, g := range u.members {
			if moved[g.ID] || u.pinned == balSkipNotMovable && g.Movable {
				continue
			}
			detail := ""
			if u.pinned == balSkipNotMovable {
				detail = g.Reason
			}
			out = append(out, balSkip{GuestID: g.ID, GuestName: g.Name, Reason: u.pinned, Detail: detail})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GuestID < out[j].GuestID })
	return out
}

// planEvacuation places every running guest on one host onto the others, for maintenance. The
// host being emptied is never a target. Guests that cannot be placed come back in Skipped with
// the reason, and the rest are still planned.
func planEvacuation(cfg balConfig, hosts []balHost, guests []balGuest, rules []balRule, from string) balPlan {
	st := newBalState(cfg, hosts, guests, rules)
	plan := balPlan{Moves: []balMove{}, Skipped: []balSkip{}}
	plan.Before = st.score()
	plan.HostsBefore = st.hostLoads()
	plan.Violations = st.violations()

	var queue []*balUnit
	for _, u := range st.units {
		running := false
		for _, g := range u.members {
			if g.HostID == from && g.Running {
				running = true
			}
		}
		if running {
			queue = append(queue, u)
		}
	}
	sort.SliceStable(queue, func(i, j int) bool {
		if queue[i].mem != queue[j].mem {
			return queue[i].mem > queue[j].mem
		}
		return queue[i].members[0].ID < queue[j].members[0].ID
	})
	for _, u := range queue {
		if u.pinned != "" {
			plan.Skipped = append(plan.Skipped, st.skipUnit(u, u.pinned, "")...)
			continue
		}
		t, _ := st.bestTarget(u)
		if t == "" {
			if missing, blocked := st.networkBlock(u); blocked {
				plan.Skipped = append(plan.Skipped, st.skipUnit(u, balSkipNetwork, strings.Join(missing, ", "))...)
				continue
			}
			plan.Skipped = append(plan.Skipped, st.skipUnit(u, balSkipNoRoom, "")...)
			continue
		}
		before := st.score()
		st.emit(&plan, u, t, balReasonMaintenance, before, st.scoreWith(from, t, 0, 0))
	}
	plan.After = st.score()
	plan.HostsAfter = st.hostLoads()
	return plan
}

// skipUnit lists a unit's guests as left in place for one reason; detail qualifies it when the
// guest itself has none to give.
func (st *balState) skipUnit(u *balUnit, reason, detail string) []balSkip {
	out := make([]balSkip, 0, len(u.members))
	for _, g := range u.members {
		if reason == balSkipNotMovable {
			detail = g.Reason
		}
		out = append(out, balSkip{GuestID: g.ID, GuestName: g.Name, Reason: reason, Detail: detail})
	}
	return out
}
