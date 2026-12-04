// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// seedBalanceVM inserts a guest on envID, with one disk on a pool when pool is true so the
// host has a known target pool.
func seedBalanceVM(t *testing.T, db *sql.DB, id, envID, state string, memMB int, pool bool) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`
		INSERT INTO plugin_addon_kvm_vms
			(id, environment_id, name, state, vcpus, memory_mb, machine_type, uuid, created_at, updated_at)
		VALUES (?, ?, ?, ?, 2, ?, 'pc-q35-8.2', ?, ?, ?)`,
		id, envID, "guest-"+id, state, memMB, "uuid-"+id, now, now); err != nil {
		t.Fatal(err)
	}
	if !pool {
		return
	}
	if _, err := db.Exec(`
		INSERT INTO plugin_addon_kvm_disks
			(id, vm_id, pool_id, pool_backend, pool_target, slot, volume_path, size_bytes, created_at, updated_at)
		VALUES (?, ?, 'pool1', 'dir', '/var/lib/vms', 0, '/var/lib/vms/x.qcow2', 1024, ?, ?)`,
		"disk-"+id, id, now, now); err != nil {
		t.Fatal(err)
	}
}

// balanceTestService has two ready hosts, env1 busy and env2 empty but with a pool.
func balanceTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	svc, _, db := newIntentTestService(t)
	for _, env := range []string{"env1", "env2"} {
		svc.storeCapability(env, &QEMUCapability{Features: map[string]bool{FeatureMigrateLive: true}})
		svc.hostCaps = map[string]cachedHostCap{}
	}
	svc.hostCaps["env1"] = cachedHostCap{threads: 16, memMB: 65536, at: time.Now()}
	svc.hostCaps["env2"] = cachedHostCap{threads: 16, memMB: 65536, at: time.Now()}
	seedBalanceVM(t, db, "ghost", "env2", StateStopped, 512, true)
	return svc, db
}

func TestDrainPlansTargetsAndExplainsWhatCannotMove(t *testing.T) {
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceVM(t, db, "vm2", "env1", StateRunning, 4096, true)
	if _, err := db.Exec(`UPDATE plugin_addon_kvm_vms SET tpm_enabled = 1 WHERE id = 'vm2'`); err != nil {
		t.Fatal(err)
	}

	items, err := svc.DrainPlan(context.Background(), "env1", nil)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]drainItem{}
	for _, item := range items {
		byID[item.ID] = item
	}
	if got := byID["vm1"]; !got.Movable || got.Target != "env2" {
		t.Fatalf("vm1 = %+v, want movable to env2", got)
	}
	if got := byID["vm2"]; got.Movable || got.Reason != drainReasons["tpm"] {
		t.Fatalf("vm2 = %+v, want unmovable because of the TPM", got)
	}
}

func TestDrainReportsMovedAndFailed(t *testing.T) {
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceVM(t, db, "vm2", "env1", StateRunning, 2048, true)
	var asked []MigrateRequest
	svc.moveGuest = func(_ context.Context, vmID string, req MigrateRequest) (MigrationStatus, error) {
		asked = append(asked, req)
		if vmID == "vm2" {
			return MigrationStatus{}, errors.New("target bridge missing")
		}
		return MigrationStatus{State: MigrationCompleted}, nil
	}

	result, err := svc.Drain(context.Background(), "env1", "u1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Moved) != 1 || result.Moved[0].ID != "vm1" || result.Moved[0].Target != "env2" {
		t.Fatalf("moved = %+v", result.Moved)
	}
	if len(result.Failed) != 1 || result.Failed[0].ID != "vm2" || result.Failed[0].Reason != "Target bridge missing" {
		t.Fatalf("failed = %+v", result.Failed)
	}
	for _, req := range asked {
		if !req.Live || req.TargetEnvironmentID != "env2" || req.TargetPoolBackend != "dir" {
			t.Fatalf("request = %+v", req)
		}
	}
	moves, err := svc.BalanceMoves(context.Background(), "")
	if err != nil || len(moves) != 2 {
		t.Fatalf("history = %+v, %v", moves, err)
	}
}

func TestDrainRefusesHostsTheCallerMayNotMigrateOnto(t *testing.T) {
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	items, err := svc.DrainPlan(context.Background(), "env1", func(env string) bool { return env != "env2" })
	if err != nil || len(items) != 1 || items[0].Movable || items[0].Reason != drainReasons[balSkipNoRoom] {
		t.Fatalf("items = %+v, %v", items, err)
	}
}

func TestApplyRefusesRecommendOnlyGroupsAndStaleMoves(t *testing.T) {
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 20000, true)
	seedBalanceVM(t, db, "vm2", "env1", StateRunning, 20000, true)
	ctx := context.Background()
	input := BalanceGroupInput{Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeRecommend}
	group, err := svc.SaveBalanceGroup(ctx, "", "u1", input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyBalance(ctx, group, "u1", nil, true); !errors.Is(err, ErrBalanceRecommendOnly) {
		t.Fatalf("recommend-only apply = %v", err)
	}

	input.Mode = balModeApproval
	group, err = svc.SaveBalanceGroup(ctx, group.ID, "u1", input)
	if err != nil {
		t.Fatal(err)
	}
	svc.moveGuest = func(context.Context, string, MigrateRequest) (MigrationStatus, error) {
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	result, err := svc.ApplyBalance(ctx, group, "u1", []ApplyMoveRef{{VMID: "vm1", To: "nowhere"}}, false)
	if err != nil || len(result.Accepted) != 0 || len(result.Stale) != 1 {
		t.Fatalf("stale approval = %+v, %v", result, err)
	}
	if _, busy := svc.balanceBusy.Load(group.ID); busy {
		t.Fatal("a refused approval left the group marked busy")
	}
}

func TestGroupValidation(t *testing.T) {
	svc, _ := balanceTestService(t)
	ctx := context.Background()
	cases := map[string]BalanceGroupInput{
		"one host":          {Name: "g", EnvironmentIDs: []string{"env1"}},
		"no name":           {EnvironmentIDs: []string{"env1", "env2"}},
		"automatic no cron": {Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeAutomatic},
		"bad mode":          {Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: "yolo"},
	}
	for name, in := range cases {
		if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
			t.Errorf("%s: err = %v, want ErrBalanceInvalid", name, err)
		}
	}
	good := BalanceGroupInput{Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeAutomatic, WindowCron: strPtr("*/30 1-5 * * *")}
	group, err := svc.SaveBalanceGroup(ctx, "", "u1", good)
	if err != nil || group.NextRunAt == nil {
		t.Fatalf("valid automatic group: %+v, %v", group, err)
	}
}

// sizedFacetSource gives the fake facet source the host sizes the imbalance row needs.
type sizedFacetSource struct{ *fakeFacetSource }

func (sizedFacetSource) hostCapacity(context.Context, string) (int, int64, error) {
	return 16, 32768, nil
}

func TestCapacityFacetCarriesAnImbalanceRow(t *testing.T) {
	src := &fakeFacetSource{guests: []VM{
		{ID: "a", EnvironmentID: "h1", State: StateRunning, MemoryMB: 16384, HostAvailable: true},
		{ID: "b", EnvironmentID: "h2", State: StateStopped, MemoryMB: 16384, HostAvailable: true},
	}}
	c := facetCollector{src: sizedFacetSource{src}, rbac: allowAll("h1", "h2"), now: func() time.Time { return facetNow }}
	res, err := c.contribute(context.Background(), facetRequest("capacity"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range res.Capacity {
		if row.Resource == "imbalance" {
			if row.Allocated < 24 || row.Allocated > 26 {
				t.Fatalf("score = %.2f, want about 25 (50%% against 0%%)", row.Allocated)
			}
			return
		}
	}
	t.Fatalf("no imbalance row in %+v", res.Capacity)
}

// cpuFacetSource adds recent processor history to the sized fake facet source.
type cpuFacetSource struct {
	sizedFacetSource
	usage map[string]float64
	err   error
}

func (s cpuFacetSource) recentCPU(context.Context, []string) (map[string]float64, error) {
	return s.usage, s.err
}

func imbalanceRows(t *testing.T, src facetSource) map[string]float64 {
	t.Helper()
	c := facetCollector{src: src, rbac: allowAll("h1", "h2"), now: func() time.Time { return facetNow }}
	res, err := c.contribute(context.Background(), facetRequest("capacity"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]float64{}
	for _, row := range res.Capacity {
		if row.Resource == "imbalance" || row.Resource == "imbalance_cpu" {
			rows[row.Resource] = row.Allocated
		}
	}
	return rows
}

func TestCapacityFacetCarriesACPUImbalanceRowBesideTheMemoryOne(t *testing.T) {
	// Memory is spread evenly, processor use is not: only the CPU row may move.
	base := &fakeFacetSource{guests: []VM{
		{ID: "a", EnvironmentID: "h1", State: StateRunning, MemoryMB: 8192, HostAvailable: true},
		{ID: "b", EnvironmentID: "h2", State: StateRunning, MemoryMB: 8192, HostAvailable: true},
	}}
	rows := imbalanceRows(t, cpuFacetSource{sizedFacetSource: sizedFacetSource{base}, usage: map[string]float64{"a": 8, "b": 0}})
	if rows["imbalance"] > 0.01 {
		t.Fatalf("memory score = %.2f, want 0 for an even memory spread", rows["imbalance"])
	}
	if rows["imbalance_cpu"] < 24 || rows["imbalance_cpu"] > 26 {
		t.Fatalf("cpu score = %.2f, want about 25 (8 of 16 threads against 0)", rows["imbalance_cpu"])
	}
}

func TestCPUImbalanceRowIsLeftOutWhenHistoryCannotBeRead(t *testing.T) {
	base := &fakeFacetSource{guests: []VM{
		{ID: "a", EnvironmentID: "h1", State: StateRunning, MemoryMB: 8192, HostAvailable: true},
		{ID: "b", EnvironmentID: "h2", State: StateRunning, MemoryMB: 4096, HostAvailable: true},
	}}
	rows := imbalanceRows(t, cpuFacetSource{sizedFacetSource: sizedFacetSource{base}, err: errors.New("db down")})
	if _, ok := rows["imbalance_cpu"]; ok {
		t.Fatal("a processor row was reported with no history")
	}
	if _, ok := rows["imbalance"]; !ok {
		t.Fatal("the memory row must survive a failed history read")
	}
}
