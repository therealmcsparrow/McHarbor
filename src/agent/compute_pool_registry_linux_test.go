// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func registerPool(t *testing.T, r *poolRegistry, id, backend, target string) {
	t.Helper()
	if err := r.register(&ComputePoolPayload{PoolID: id, Backend: backend, Target: target}); err != nil {
		t.Fatalf("register %s: %v", id, err)
	}
}

func mustPoolRegistry(t *testing.T, dir string) *poolRegistry {
	t.Helper()
	r, err := newPoolRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPoolRegistryUnarmedKeepsTheClientsValues(t *testing.T) {
	r, err := newPoolRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	disk := VMDiskSpec{PoolID: "p1", PoolBackend: "dir", PoolTarget: "/srv/client"}
	if err := r.applyToVM(&VMPayload{Disk: &disk}); err != nil || disk.PoolTarget != "/srv/client" {
		t.Fatalf("an unarmed registry changed or refused a request: %+v %v", disk, err)
	}
}

func TestPoolRegistryRefusesAnUnknownIDOnceArmed(t *testing.T) {
	r := mustPoolRegistry(t, t.TempDir())
	registerPool(t, r, "p1", "dir", "/srv/pools/one")

	unknown := &VMPayload{Disk: &VMDiskSpec{PoolID: "nope", PoolBackend: "dir", PoolTarget: "/srv/pools/one"}}
	err := r.applyToVM(unknown)
	if !errors.Is(err, errPoolUnknown) || poolErrorCode(err) != poolUnknownCode {
		t.Fatalf("an unregistered pool id was accepted: %v", err)
	}

	noID := &CTPayload{Spec: &CTSpec{PoolBackend: "dir", PoolTarget: "/srv/elsewhere"}}
	if err := r.applyToCT(noID); !errors.Is(err, errPoolUnknown) {
		t.Fatalf("a target with no pool id slipped past the registry: %v", err)
	}
}

func TestPoolRegistryIgnoresTheClientsBackendAndTarget(t *testing.T) {
	r := mustPoolRegistry(t, t.TempDir())
	registerPool(t, r, "p1", "dir", "/srv/pools/one")

	vm := &VMPayload{
		Spec:    &VMSpec{Disks: []VMDiskSpec{{PoolID: "p1", PoolBackend: "zfs", PoolTarget: "/etc"}, {VolumePath: "/srv/iso/x.iso"}}},
		Migrate: &VMMigrateSpec{Disks: []VMMigrateDisk{{PoolID: "p1", PoolTarget: "/root"}}},
	}
	if err := r.applyToVM(vm); err != nil {
		t.Fatal(err)
	}
	if d := vm.Spec.Disks[0]; d.PoolBackend != "dir" || d.PoolTarget != "/srv/pools/one" {
		t.Fatalf("the client's pool survived: %+v", d)
	}
	if vm.Spec.Disks[1].PoolTarget != "" {
		t.Fatalf("a disk outside any pool was given one: %+v", vm.Spec.Disks[1])
	}
	if vm.Migrate.Disks[0].PoolTarget != "/srv/pools/one" {
		t.Fatalf("a migration disk kept the client's target: %+v", vm.Migrate.Disks[0])
	}

	ct := &CTPayload{Spec: &CTSpec{PoolID: "p1", PoolBackend: "btrfs", PoolTarget: "/"}, Restore: &CTRestoreSpec{PoolID: "p1", PoolBackend: "zfs"}}
	if err := r.applyToCT(ct); err != nil {
		t.Fatal(err)
	}
	if ct.Spec.PoolTarget != "/srv/pools/one" || ct.Restore.PoolBackend != "dir" {
		t.Fatalf("a container message kept the client's pool: %+v %+v", ct.Spec, ct.Restore)
	}
}

func TestPoolRegistryRevalidatesTheTarget(t *testing.T) {
	r := mustPoolRegistry(t, t.TempDir())
	for _, bad := range []ComputePoolPayload{
		{PoolID: "p1", Backend: "dir", Target: "/etc"},
		{PoolID: "p1", Backend: "dir", Target: "/srv/../etc"},
		{PoolID: "p1", Backend: "btrfs", Target: "relative"},
		{PoolID: "p1", Backend: "nfs", Target: "/srv/x"},
		{PoolID: "../p1", Backend: "dir", Target: "/srv/x"},
	} {
		if err := r.register(&bad); err == nil {
			t.Errorf("registered %+v", bad)
		}
	}
	if r.state.Armed {
		t.Fatal("a refused registration armed the registry")
	}
}

func TestPoolRegistryPersistsAndRemoves(t *testing.T) {
	dir := t.TempDir()
	r := mustPoolRegistry(t, dir)
	registerPool(t, r, "p1", "dir", "/srv/pools/one")
	registerPool(t, r, "p2", "zfs", "tank/vms")

	reloaded, err := newPoolRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	backend, target := "", ""
	if err := reloaded.resolve("p2", &backend, &target); err != nil || backend != "zfs" || target != "tank/vms" {
		t.Fatalf("p2 after reload: %s %s %v", backend, target, err)
	}

	if err := reloaded.register(&ComputePoolPayload{PoolID: "p1", Removed: true}); err != nil {
		t.Fatal(err)
	}
	again := mustPoolRegistry(t, dir)
	if err := again.resolve("p1", &backend, &target); !errors.Is(err, errPoolUnknown) {
		t.Fatalf("a removed pool still resolves: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, poolRegistryFile+".tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary file was left behind: %v", err)
	}
}

func TestPoolRegistryDropsAHandEditedEntryThatFailsValidation(t *testing.T) {
	dir := t.TempDir()
	raw := `{"armed":true,"pools":{"good":{"backend":"dir","target":"/srv/pools/a"},"bad":{"backend":"dir","target":"/etc"}}}`
	if err := os.WriteFile(filepath.Join(dir, poolRegistryFile), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := newPoolRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	backend, target := "", ""
	if err := r.resolve("bad", &backend, &target); !errors.Is(err, errPoolUnknown) {
		t.Fatalf("a pool rooted at /etc was loaded from disk: %s %v", target, err)
	}
	if err := r.resolve("good", &backend, &target); err != nil || target != "/srv/pools/a" {
		t.Fatalf("the valid entry was lost: %v", err)
	}
}
