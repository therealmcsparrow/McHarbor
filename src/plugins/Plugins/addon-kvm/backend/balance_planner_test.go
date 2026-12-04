// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func testCfg() balConfig {
	return balConfig{Threshold: 5, MinGain: 0.5, MaxMoves: 10, CPUWeight: 0.5}
}

func twoHosts() []balHost {
	return []balHost{
		{ID: "a", Name: "a", CPUThreads: 16, MemoryMB: 65536, Eligible: true},
		{ID: "b", Name: "b", CPUThreads: 16, MemoryMB: 65536, Eligible: true},
	}
}

func guest(id, host string, mem int64, cpu float64) balGuest {
	return balGuest{ID: id, Name: id, HostID: host, VCPUs: 2, MemoryMB: mem, CPUUsage: cpu, Running: true, Movable: true}
}

func TestPlanBalanceMovesLoadToTheEmptyHost(t *testing.T) {
	guests := []balGuest{guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2), guest("v3", "a", 8192, 1)}
	plan := planBalance(testCfg(), twoHosts(), guests, nil)
	if len(plan.Moves) == 0 {
		t.Fatalf("expected a move, got none (score %.2f)", plan.Before)
	}
	if plan.After >= plan.Before {
		t.Fatalf("score did not improve: %.2f -> %.2f", plan.Before, plan.After)
	}
	for _, m := range plan.Moves {
		if m.From != "a" || m.To != "b" || !m.Live {
			t.Fatalf("unexpected move %+v", m)
		}
	}
}

func TestPlanBalanceBelowThresholdProposesNothing(t *testing.T) {
	guests := []balGuest{guest("v1", "a", 4096, 0.5), guest("v2", "b", 4096, 0.5)}
	if plan := planBalance(testCfg(), twoHosts(), guests, nil); len(plan.Moves) != 0 {
		t.Fatalf("balanced cluster produced moves: %+v", plan.Moves)
	}
}

func TestAntiAffinityIsRepairedAndRespected(t *testing.T) {
	guests := []balGuest{guest("v1", "a", 4096, 0.5), guest("v2", "a", 4096, 0.5)}
	rules := []balRule{{ID: "r", Name: "r", Kind: balKindAnti, GuestIDs: []string{"v1", "v2"}}}
	plan := planBalance(testCfg(), twoHosts(), guests, rules)
	if len(plan.Violations) != 1 || len(plan.Moves) != 1 || plan.Moves[0].Reason != balReasonAnti {
		t.Fatalf("want one repair move, got %+v violations %+v", plan.Moves, plan.Violations)
	}
}

func TestAffinityKeepsGroupTogether(t *testing.T) {
	guests := []balGuest{guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)}
	rules := []balRule{{ID: "r", Name: "r", Kind: balKindAffinity, GuestIDs: []string{"v1", "v2"}}}
	plan := planBalance(testCfg(), twoHosts(), guests, rules)
	if len(plan.Moves) != 0 && len(plan.Moves) != 2 {
		t.Fatalf("an affinity group moved apart: %+v", plan.Moves)
	}
	if len(plan.Moves) == 2 && plan.Moves[0].To != plan.Moves[1].To {
		t.Fatalf("group split across targets: %+v", plan.Moves)
	}
}

func TestUnmovableGuestIsSkippedWithItsReason(t *testing.T) {
	g := guest("v1", "a", 30000, 4)
	g.Movable, g.Reason = false, "snapshots"
	plan := planBalance(testCfg(), twoHosts(), []balGuest{g}, nil)
	if len(plan.Moves) != 0 || len(plan.Skipped) != 1 || plan.Skipped[0].Detail != "snapshots" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestEvacuationNeverTargetsTheDrainedHostAndReportsNoRoom(t *testing.T) {
	hosts := twoHosts()
	guests := []balGuest{guest("v1", "a", 8192, 1), guest("big", "a", 60000, 1)}
	plan := planEvacuation(testCfg(), hosts, guests, nil, "a")
	if len(plan.Moves) != 1 || plan.Moves[0].GuestID != "v1" || plan.Moves[0].To != "b" {
		t.Fatalf("moves = %+v", plan.Moves)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].GuestID != "big" || plan.Skipped[0].Reason != balSkipNoRoom {
		t.Fatalf("skipped = %+v", plan.Skipped)
	}
}

func TestGuestWhoseBridgeIsMissingEverywhereIsReportedNotMoved(t *testing.T) {
	hosts := twoHosts()
	hosts[0].Networks = map[string]bool{"br0": true, "br1": true}
	hosts[1].Networks = map[string]bool{"br0": true}
	g, other := guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)
	g.Networks = []string{"br0", "br1"}
	plan := planBalance(testCfg(), hosts, []balGuest{g, other}, nil)
	for _, m := range plan.Moves {
		if m.GuestID == "v1" {
			t.Fatalf("moved a guest onto a host without its bridge: %+v", plan.Moves)
		}
	}
	if len(plan.Moves) == 0 {
		t.Fatal("the guest with no bridge needs should still have been balanced across")
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Reason != balSkipNetwork || plan.Skipped[0].Detail != "br1" {
		t.Fatalf("skipped = %+v, want network_missing naming br1", plan.Skipped)
	}
}

func TestGuestWithItsBridgeStillMoves(t *testing.T) {
	hosts := twoHosts()
	hosts[0].Networks = map[string]bool{"br0": true}
	hosts[1].Networks = map[string]bool{"br0": true}
	g, other := guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)
	g.Networks = []string{"br0"}
	if plan := planBalance(testCfg(), hosts, []balGuest{g, other}, nil); len(plan.Moves) == 0 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestEvacuationNamesTheMissingBridge(t *testing.T) {
	hosts := twoHosts()
	hosts[1].Networks = map[string]bool{}
	g := guest("v1", "a", 4096, 1)
	g.Networks = []string{"br7"}
	plan := planEvacuation(testCfg(), hosts, []balGuest{g}, nil, "a")
	if len(plan.Moves) != 0 || len(plan.Skipped) != 1 || plan.Skipped[0].Reason != balSkipNetwork || plan.Skipped[0].Detail != "br7" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestUnknownBridgesNeverHoldAGuestBack(t *testing.T) {
	g, other := guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)
	g.Networks, other.Networks = []string{"br0"}, []string{"br0"}
	if plan := planBalance(testCfg(), twoHosts(), []balGuest{g, other}, nil); len(plan.Moves) == 0 {
		t.Fatalf("a host whose bridges could not be read pinned a guest: %+v", plan)
	}
}

func TestHostWithNoPoolNeverReceivesAGuest(t *testing.T) {
	hosts := twoHosts()
	hosts[1].NoTarget = true
	guests := []balGuest{guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)}
	if plan := planBalance(testCfg(), hosts, guests, nil); len(plan.Moves) != 0 {
		t.Fatalf("moved onto a host with no pool: %+v", plan.Moves)
	}
}

// randomCluster builds a cluster with no rule violations, so the score must never get worse.
func randomCluster(r *rand.Rand) ([]balHost, []balGuest, []balRule) {
	nh := 2 + r.Intn(4)
	hosts := make([]balHost, nh)
	for i := range hosts {
		hosts[i] = balHost{ID: fmt.Sprintf("h%d", i), CPUThreads: 8 + r.Intn(24), MemoryMB: int64(16384 + r.Intn(10)*16384), Eligible: r.Intn(8) != 0,
			NoTarget: r.Intn(5) == 0}
		if r.Intn(3) != 0 {
			hosts[i].Networks = map[string]bool{}
			for _, n := range []string{"br0", "br1", "br2"} {
				if r.Intn(3) != 0 {
					hosts[i].Networks[n] = true
				}
			}
			hosts[i].Networks["vmbr9"] = r.Intn(2) == 0
			if r.Intn(2) == 0 {
				hosts[i].NetMap = map[string]string{"br1": "vmbr9"}
				if r.Intn(3) == 0 {
					hosts[i].NetMap["br2"] = "absent"
				}
			}
		}
	}
	ng := r.Intn(25)
	guests := make([]balGuest, ng)
	for i := range guests {
		guests[i] = balGuest{
			ID: fmt.Sprintf("g%02d", i), Name: fmt.Sprintf("g%02d", i), HostID: hosts[r.Intn(nh)].ID,
			VCPUs: 1 + r.Intn(4), MemoryMB: int64(512 + r.Intn(16)*1024), CPUUsage: r.Float64() * 3,
			Running: r.Intn(5) != 0, Movable: r.Intn(6) != 0,
		}
		for _, n := range []string{"br0", "br1", "br2"} {
			if r.Intn(3) == 0 {
				guests[i].Networks = append(guests[i].Networks, n)
			}
		}
	}
	var rules []balRule
	for k := 0; k < r.Intn(4) && ng > 3; k++ {
		kind := balKindAnti
		if r.Intn(2) == 0 {
			kind = balKindAffinity
		}
		ids := []string{guests[r.Intn(ng)].ID, guests[r.Intn(ng)].ID, guests[r.Intn(ng)].ID}
		rules = append(rules, balRule{ID: fmt.Sprintf("r%d", k), Name: "r", Kind: kind, GuestIDs: ids})
	}
	return hosts, guests, rules
}

func TestPlanBalanceProperties(t *testing.T) {
	constrained, blocked, mapped := 0, 0, 0
	for seed := int64(0); seed < 400; seed++ {
		r := rand.New(rand.NewSource(seed))
		hosts, guests, rules := randomCluster(r)
		cfg := testCfg()
		plan := planBalance(cfg, hosts, guests, rules)

		replay := newBalState(cfg, hosts, guests, rules)
		before := len(replay.violations())
		if len(plan.Moves) > cfg.MaxMoves {
			t.Fatalf("seed %d: %d moves exceed the cap", seed, len(plan.Moves))
		}
		byID := map[string]*balGuest{}
		for _, g := range replay.guests {
			byID[g.ID] = g
		}
		var last *balUnit
		for _, m := range plan.Moves {
			g := byID[m.GuestID]
			if g == nil || !g.Movable {
				t.Fatalf("seed %d: bad move %+v", seed, m)
			}
			u := replay.unitOf[g.ID]
			if u.pinned != "" {
				t.Fatalf("seed %d: moved a pinned unit %+v (%s)", seed, m, u.pinned)
			}
			if u == last && g.HostID == m.To {
				continue
			}
			if g.HostID != m.From || m.To == m.From || replay.hosts[m.To] == nil {
				t.Fatalf("seed %d: bad move %+v", seed, m)
			}
			if !replay.fits(u, m.To) || replay.violates(u, m.To) {
				t.Fatalf("seed %d: move %+v overfills or breaks a rule", seed, m)
			}
			if replay.hosts[m.To].NoTarget {
				t.Fatalf("seed %d: move %+v lands on a host with no target pool", seed, m)
			}
			if missing := replay.missingNetworks(u, m.To); len(missing) > 0 {
				t.Fatalf("seed %d: move %+v lands where bridges %v are missing", seed, m, missing)
			}
			if h := replay.hosts[m.To]; h.Networks != nil {
				for _, member := range u.members {
					for _, n := range member.Networks {
						constrained++
						if h.NetMap != nil {
							mapped++
						}
						if !h.Networks[resolveBridge(h.NetMap, n)] {
							t.Fatalf("seed %d: move %+v puts %s on a host without bridge %s (as %s)", seed, m, member.ID, n, resolveBridge(h.NetMap, n))
						}
					}
				}
			}
			if u.mem > 0 && replay.memUsed[m.To]+u.mem > memCap(replay.hosts[m.To]) {
				t.Fatalf("seed %d: move %+v overfills the target's memory", seed, m)
			}
			if u.cpu > 0 && replay.cpuUsed[m.To]+u.cpu > float64(replay.hosts[m.To].CPUThreads) {
				t.Fatalf("seed %d: move %+v overfills the target's processors", seed, m)
			}
			replay.place(u, m.To)
			last = u
		}
		for _, k := range plan.Skipped {
			if k.Reason == balSkipNetwork {
				blocked++
			}
		}
		after := len(replay.violations())
		if after > before {
			t.Fatalf("seed %d: plan added rule violations (%d -> %d)", seed, before, after)
		}
		if before == 0 && plan.After > plan.Before+1e-9 {
			t.Fatalf("seed %d: score got worse %.4f -> %.4f", seed, plan.Before, plan.After)
		}
		if d := replay.score() - plan.After; d > 1e-6 || d < -1e-6 {
			t.Fatalf("seed %d: reported score %.4f differs from the replayed %.4f", seed, plan.After, replay.score())
		}
	}
	if constrained == 0 || blocked == 0 || mapped == 0 {
		t.Fatalf("the generator never exercised the bridge constraint (checked %d, blocked %d, through a map %d)", constrained, blocked, mapped)
	}
}

func TestBridgeMapLetsAGuestMoveToAHostThatNamesTheNetworkDifferently(t *testing.T) {
	hosts := twoHosts()
	hosts[0].Networks = map[string]bool{"br0": true}
	hosts[1].Networks = map[string]bool{"vmbr0": true}
	g, other := guest("v1", "a", 16384, 2), guest("v2", "a", 16384, 2)
	g.Networks, other.Networks = []string{"br0"}, []string{"br0"}

	plan := planBalance(testCfg(), hosts, []balGuest{g, other}, nil)
	if len(plan.Moves) != 0 || len(plan.Skipped) == 0 || plan.Skipped[0].Reason != balSkipNetwork {
		t.Fatalf("without a map the guests must stay: %+v", plan)
	}
	hosts[1].NetMap = map[string]string{"br0": "vmbr0"}
	if plan = planBalance(testCfg(), hosts, []balGuest{g, other}, nil); len(plan.Moves) == 0 {
		t.Fatalf("with br0 mapped to vmbr0 the guests should move: %+v", plan)
	}
	hosts[1].NetMap = map[string]string{"br0": "vmbr7"}
	plan = planBalance(testCfg(), hosts, []balGuest{g, other}, nil)
	if len(plan.Moves) != 0 || plan.Skipped[0].Detail != "br0 -> vmbr7" {
		t.Fatalf("a map onto a bridge the host lacks must not count: %+v", plan)
	}
}

func TestEvacuationUsesTheBridgeMapAndCarriesUnverifiedLinks(t *testing.T) {
	hosts := twoHosts()
	hosts[0].Networks = map[string]bool{"br0": true}
	hosts[1].Networks = map[string]bool{"vmbr0": true}
	hosts[1].NetMap = map[string]string{"br0": "vmbr0"}
	g := guest("v1", "a", 4096, 1)
	g.Networks, g.Unverified = []string{"br0"}, []string{"eth1"}
	plan := planEvacuation(testCfg(), hosts, []balGuest{g}, nil, "a")
	if len(plan.Moves) != 1 || plan.Moves[0].To != "b" {
		t.Fatalf("plan = %+v", plan)
	}
	if got := plan.Moves[0].Unverified; len(got) != 1 || got[0] != "eth1" {
		t.Fatalf("the move should say the macvlan parent eth1 was not verified, got %v", got)
	}
}
