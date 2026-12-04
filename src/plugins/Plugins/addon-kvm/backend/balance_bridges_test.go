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

func seedMacvlanNIC(t *testing.T, db *sql.DB, vmID, parent string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`
		INSERT INTO plugin_addon_kvm_nics (id, vm_id, network_id, bridge, attach_kind, parent_link, slot, model, mac, created_at, updated_at)
		VALUES (?, ?, 'net2', '', 'macvlan', ?, 1, 'virtio', ?, ?, ?)`,
		"mv-"+vmID, vmID, parent, "52:54:00:00:00:02", now, now); err != nil {
		t.Fatal(err)
	}
}

func TestRewriteNICsRenamesOnlyBridgeInterfacesTheMapNames(t *testing.T) {
	nics := []NIC{
		{ID: "n1", NetworkID: "net1", Bridge: "br-lab", VLANTag: 20, AttachKind: "bridge"},
		{ID: "n2", Bridge: "br0"},
		{ID: "n3", Bridge: "br-lab", AttachKind: "macvlan", ParentLink: "eth0"},
		{ID: "n4", Bridge: "other"},
	}
	got := rewriteNICs(nics, map[string]string{"br-lab": "vmbr1", "br0": "br0"})
	if len(got) != 1 {
		t.Fatalf("rewrote %+v, want only n1", got)
	}
	want := MigrateNIC{NICID: "n1", NetworkID: "net1", Bridge: "vmbr1", VLANTag: 20, AttachKind: "bridge"}
	if got[0] != want {
		t.Fatalf("n1 = %+v, want %+v (everything but the bridge carried over)", got[0], want)
	}
	if rewriteNICs(nics, nil) != nil {
		t.Fatal("no map must rewrite nothing")
	}
}

func TestTargetSpecAppliesTheRewrittenBridge(t *testing.T) {
	svc, _, db := emptyHostService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br-lab")
	vm, err := svc.Get(context.Background(), "vm1")
	if err != nil {
		t.Fatal(err)
	}
	job := &migrationJob{vm: vm, req: MigrateRequest{NICs: rewriteNICs(vm.NICs, map[string]string{"br-lab": "vmbr1"})}}
	spec := svc.targetSpec(context.Background(), job, nil)
	if len(spec.NICs) != 1 || spec.NICs[0].Bridge != "vmbr1" {
		t.Fatalf("the target definition keeps %+v, want bridge vmbr1", spec.NICs)
	}
	if vm.NICs[0].Bridge != "br-lab" {
		t.Fatal("the source guest's own record must keep its bridge until the move lands")
	}
}

func TestGroupBridgeMapIsValidatedAgainstWhatTheTargetReports(t *testing.T) {
	svc, rpc, _ := emptyHostService(t)
	rpc.reply = []byte(twoBridgeProbe)
	ctx := context.Background()
	in := BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool:    &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
		HostBridgeMaps: map[string]map[string]string{"env2": {"br-lab": "br0"}},
	}
	group, err := svc.SaveBalanceGroup(ctx, "", "u1", in)
	if err != nil {
		t.Fatal(err)
	}
	read, err := svc.BalanceGroup(ctx, group.ID)
	if err != nil || read.HostBridgeMaps["env2"]["br-lab"] != "br0" {
		t.Fatalf("host map did not round-trip: %+v, %v", read.HostBridgeMaps, err)
	}

	in.HostBridgeMaps = map[string]map[string]string{"env2": {"br-lab": "vmbr-nope"}}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("a target bridge the host does not report = %v", err)
	}
	in.HostBridgeMaps = map[string]map[string]string{"stranger": {"a": "br0"}}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("a map for a host outside the group = %v", err)
	}
	in.HostBridgeMaps, in.BridgeMap = nil, map[string]string{"a b": "br0"}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("a name that is not a bridge = %v", err)
	}
	in.BridgeMap = map[string]string{"br-lab": "vmbr-nope"}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("a group-wide target no host has = %v", err)
	}

	cleared, err := svc.SaveBalanceGroup(ctx, group.ID, "u1", BalanceGroupInput{HostBridgeMaps: map[string]map[string]string{}})
	if err != nil || len(cleared.HostBridgeMaps) != 0 || cleared.Name != "g" || cleared.DefaultPool == nil {
		t.Fatalf("an update naming only the maps must clear them and keep the rest: %+v, %v", cleared, err)
	}
}

func TestDrainMovesAGuestThroughTheGroupsBridgeMap(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(twoBridgeProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br-lab")
	ctx := context.Background()
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool: &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
		BridgeMap:   map[string]string{"br-lab": "br0"},
	}); err != nil {
		t.Fatal(err)
	}
	items, err := svc.DrainPlan(ctx, "env1", nil)
	if err != nil || len(items) != 1 || !items[0].Movable {
		t.Fatalf("a mapped bridge must count as available: %+v, %v", items, err)
	}
	var asked []MigrateRequest
	svc.moveGuest = func(_ context.Context, _ string, req MigrateRequest) (MigrationStatus, error) {
		asked = append(asked, req)
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	if _, err := svc.Drain(ctx, "env1", "u1", nil); err != nil || len(asked) != 1 {
		t.Fatalf("drain: %+v, %v", asked, err)
	}
	if len(asked[0].NICs) != 1 || asked[0].NICs[0].Bridge != "br0" || asked[0].NICs[0].NICID != "nic-vm1" {
		t.Fatalf("the migration must re-home the interface onto br0, got %+v", asked[0].NICs)
	}
}

func TestMacvlanParentsAreReportedNotVerified(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(twoBridgeProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br0")
	seedMacvlanNIC(t, db, "vm1", "eth7")
	ctx := context.Background()
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool: &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
	}); err != nil {
		t.Fatal(err)
	}
	plan, _, err := svc.planDrain(ctx, "env1", nil)
	if err != nil || len(plan.Moves) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if got := plan.Moves[0].Unverified; len(got) != 1 || got[0] != "eth7" {
		t.Fatalf("unverified = %v, want [eth7]", got)
	}
}

const macvlanProbe = `{"capability":{"canRunVms":true,"hostCpus":16,"hostMemoryBytes":68719476736,` +
	`"bridges":[{"name":"br0","kind":"bridge"}],"macvlanParents":["eth0","bond0"]}}`

func macvlanGroup(t *testing.T, svc *Service) {
	t.Helper()
	if _, err := svc.SaveBalanceGroup(context.Background(), "", "u1", BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool: &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMacvlanParentMissingOnAReportingTargetBlocksTheMove(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(macvlanProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br0")
	seedMacvlanNIC(t, db, "vm1", "eth7")
	macvlanGroup(t, svc)
	plan, _, err := svc.planDrain(context.Background(), "env1", nil)
	if err != nil || len(plan.Moves) != 0 {
		t.Fatalf("a macvlan parent the target does not have must hold the guest back: %+v, %v", plan, err)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Detail != "eth7 (macvlan)" {
		t.Fatalf("skipped = %+v, want the missing parent named", plan.Skipped)
	}
}

func TestMacvlanParentPresentOnAReportingTargetIsVerified(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(macvlanProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br0")
	seedMacvlanNIC(t, db, "vm1", "eth0")
	macvlanGroup(t, svc)
	plan, _, err := svc.planDrain(context.Background(), "env1", nil)
	if err != nil || len(plan.Moves) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if got := plan.Moves[0].Unverified; len(got) != 0 {
		t.Fatalf("a parent the target reports must be verified, not listed as unverified: %v", got)
	}
}

func TestRunMoveRefusesAMissingMacvlanParentOnAReportingTarget(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(macvlanProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br0")
	seedMacvlanNIC(t, db, "vm1", "eth7")
	_, missing := svc.rehomeForTarget(context.Background(), "vm1", "env2", balPools{})
	if len(missing) != 1 || missing[0] != "eth7 (macvlan)" {
		t.Fatalf("missing = %v, want [eth7 (macvlan)]", missing)
	}
}

func TestOlderAgentWithoutMacvlanParentsKeepsTheUnverifiedPath(t *testing.T) {
	if got := convertCapability(&agentCapability{}); got.MacvlanKnown {
		t.Fatalf("an agent that sends no macvlanParents must read as not reporting: %+v", got)
	}
	empty := []string{}
	if got := convertCapability(&agentCapability{MacvlanParents: &empty}); !got.MacvlanKnown || len(got.MacvlanParents) != 0 {
		t.Fatalf("an empty list is a real answer: %+v", got)
	}
}
