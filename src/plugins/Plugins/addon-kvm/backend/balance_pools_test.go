// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

// emptyHostService has env1 busy and env2 with no guest at all, so no pool can be learned there.
func emptyHostService(t *testing.T) (*Service, *fakeGuestRPC, *sql.DB) {
	t.Helper()
	svc, rpc, db := newIntentTestService(t)
	svc.hostCaps = map[string]cachedHostCap{}
	for _, env := range []string{"env1", "env2"} {
		svc.storeCapability(env, &QEMUCapability{Features: map[string]bool{FeatureMigrateLive: true}})
		svc.hostCaps[env] = cachedHostCap{threads: 16, memMB: 65536, at: time.Now()}
	}
	return svc, rpc, db
}

func seedBalanceNIC(t *testing.T, db *sql.DB, vmID, bridge string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`
		INSERT INTO plugin_addon_kvm_nics (id, vm_id, network_id, bridge, slot, model, mac, created_at, updated_at)
		VALUES (?, ?, 'net1', ?, 0, 'virtio', ?, ?, ?)`, "nic-"+vmID, vmID, bridge, "52:54:00:00:00:01", now, now); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyHostCannotReceiveWithoutAPoolAndCanWithOne(t *testing.T) {
	svc, db := func() (*Service, *sql.DB) { s, _, d := emptyHostService(t); return s, d }()
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	ctx := context.Background()

	items, err := svc.DrainPlan(ctx, "env1", nil)
	if err != nil || len(items) != 1 || items[0].Movable {
		t.Fatalf("no pool anywhere: items = %+v, %v", items, err)
	}

	group, err := svc.SaveBalanceGroup(ctx, "", "u1", BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool: &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
	})
	if err != nil {
		t.Fatal(err)
	}
	read, err := svc.BalanceGroup(ctx, group.ID)
	if err != nil || read.DefaultPool == nil || read.DefaultPool.ID != "poolD" {
		t.Fatalf("default pool did not round-trip: %+v, %v", read, err)
	}
	items, err = svc.DrainPlan(ctx, "env1", nil)
	if err != nil || len(items) != 1 || !items[0].Movable || items[0].Target != "env2" {
		t.Fatalf("with a default pool: items = %+v, %v", items, err)
	}

	var asked []MigrateRequest
	svc.moveGuest = func(_ context.Context, _ string, req MigrateRequest) (MigrationStatus, error) {
		asked = append(asked, req)
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	if _, err := svc.Drain(ctx, "env1", "u1", nil); err != nil || len(asked) != 1 || asked[0].TargetPoolID != "poolD" || asked[0].TargetPoolTarget != "/srv/vms" {
		t.Fatalf("drain did not use the default pool: %+v, %v", asked, err)
	}
}

func TestHostPoolBeatsTheDefaultAndMustBelongToTheGroup(t *testing.T) {
	svc, _, _ := emptyHostService(t)
	ctx := context.Background()
	in := BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
		DefaultPool: &BalancePool{ID: "poolD", Backend: "dir", Target: "/srv/vms"},
		HostPools:   map[string]BalancePool{"env2": {ID: "poolH", Backend: "dir", Target: "/srv/fast"}},
	}
	group, err := svc.SaveBalanceGroup(ctx, "", "u1", in)
	if err != nil {
		t.Fatal(err)
	}
	ref, found, err := svc.poolForHost(ctx, "env2", group.pools())
	if err != nil || !found || ref.ID != "poolH" || ref.Target != "/srv/fast" {
		t.Fatalf("host pool = %+v %v %v", ref, found, err)
	}
	in.HostPools = map[string]BalancePool{"stranger": {ID: "p", Backend: "dir", Target: "/srv/x"}}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("a pool for a host outside the group = %v", err)
	}
	in.HostPools = map[string]BalancePool{"env2": {ID: "p", Backend: "dir", Target: "relative/path"}}
	if _, err := svc.SaveBalanceGroup(ctx, "", "u1", in); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("an unusable pool path = %v", err)
	}
}

const twoBridgeProbe = `{"capability":{"canRunVms":true,"hostCpus":16,"hostMemoryBytes":68719476736,` +
	`"bridges":[{"name":"br0","kind":"bridge"},{"name":"eth0","kind":"physical"}]}}`

func TestVMWhoseBridgeIsMissingOnTheTargetIsNotMovable(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(twoBridgeProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br-lab")
	seedBalanceVM(t, db, "ghost", "env2", StateStopped, 512, true)

	items, err := svc.DrainPlan(context.Background(), "env1", nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	if items[0].Movable || !strings.Contains(items[0].Reason, "br-lab") {
		t.Fatalf("item = %+v, want not movable naming br-lab", items[0])
	}

	moved := false
	svc.moveGuest = func(context.Context, string, MigrateRequest) (MigrationStatus, error) {
		moved = true
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	err = svc.runMove(context.Background(), balMove{GuestID: "vm1", To: "env2", Live: true}, balPools{})
	if !errors.Is(err, ErrBalanceInvalid) || !strings.Contains(err.Error(), "br-lab") || moved {
		t.Fatalf("apply-time check: err = %v, migration started = %v", err, moved)
	}
}

func TestVMWhoseBridgeExistsOnTheTargetMoves(t *testing.T) {
	svc, rpc, db := emptyHostService(t)
	rpc.reply = []byte(twoBridgeProbe)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 4096, true)
	seedBalanceNIC(t, db, "vm1", "br0")
	seedBalanceVM(t, db, "ghost", "env2", StateStopped, 512, true)
	items, err := svc.DrainPlan(context.Background(), "env1", nil)
	if err != nil || len(items) != 1 || !items[0].Movable {
		t.Fatalf("items = %+v, %v", items, err)
	}
}
