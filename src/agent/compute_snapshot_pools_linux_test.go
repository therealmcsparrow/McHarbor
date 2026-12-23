// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// TestRevertOnRealPools goes back and forth on a real ZFS or LVM thin pool. It needs one to
// play with, named by MCHARBOR_TEST_ZFS_POOL (tank/test) or MCHARBOR_TEST_LVM_POOL (vg/thin),
// and creates and removes its own volume there.
func TestRevertOnRealPools(t *testing.T) {
	for _, tc := range []struct {
		backend, env string
		driver       storage.Driver
		keepsNewer   bool
	}{
		{storage.BackendZFS, "MCHARBOR_TEST_ZFS_POOL", storage.NewZFSDriver(), false},
		{storage.BackendLVM, "MCHARBOR_TEST_LVM_POOL", storage.NewLVMDriver(), true},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			target := os.Getenv(tc.env)
			if target == "" {
				t.Skipf("%s is not set", tc.env)
			}
			ctx := context.Background()
			old := vm.RuntimeRoot()
			vm.SetRuntimeRoot(t.TempDir())
			t.Cleanup(func() { vm.SetRuntimeRoot(old) })

			pool := storage.Pool{ID: "p", Backend: tc.backend, Target: target}
			volume, err := tc.driver.CreateVolume(ctx, storage.CreateVolumeRequest{
				Pool: pool, Name: "mcharbor-revert-test", Kind: storage.VolumeDisk, Size: 64 << 20, Sparse: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			rt := &computeRuntime{
				logger: slog.New(slog.DiscardHandler),
				vms:    vm.NewManager(noUnits{}, func(vm.Event) {}, func(vm.State) {}),
				pools:  storage.NewRegistry(tc.driver),
			}
			// udev names a device, and looks inside it, a moment after the command returns.
			settle := func() {
				t.Helper()
				qemuTool(t, "udevadm", "settle", "--timeout=30")
			}
			settle()
			call := func(kind, name string) (VMPayload, error) {
				var reply VMPayload
				err := rt.handleVMSnapshot(ctx, kind, &VMPayload{VMID: "vm-1", SnapshotName: name, Spec: &VMSpec{Disks: []VMDiskSpec{{
					DiskID: "d0", PoolID: "p", PoolBackend: tc.backend, PoolTarget: target, VolumePath: volume.Path, Format: "raw",
				}}}}, &reply)
				return reply, err
			}
			must := func(kind, name string) VMPayload {
				t.Helper()
				settle()
				reply, err := call(kind, name)
				if err != nil {
					t.Fatalf("%s %s: %v", kind, name, err)
				}
				settle()
				return reply
			}
			t.Cleanup(func() {
				settle()
				for _, name := range otherManifestNames("vm-1", "") {
					if _, err := call(MsgVMSnapshotDelete, name); err != nil {
						t.Error(err)
					}
				}
				settle()
				if err := tc.driver.DeleteVolume(ctx, pool, volume.Path); err != nil {
					t.Error(err)
				}
			})
			write := func(b byte) {
				t.Helper()
				file, err := os.OpenFile(volume.Path, os.O_WRONLY|os.O_SYNC, 0)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write(bytes.Repeat([]byte{b}, 64<<10)); err != nil {
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
			}
			holds := func(b byte, when string) {
				t.Helper()
				file, err := os.Open(volume.Path)
				if err != nil {
					t.Fatal(err)
				}
				got := make([]byte, 64<<10)
				if _, err := file.Read(got); err != nil {
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, bytes.Repeat([]byte{b}, len(got))) {
					t.Fatalf("%s: the disk starts with %#x, want %#x", when, got[0], b)
				}
			}

			write(0x11)
			must(MsgVMSnapshotCreate, "first")
			write(0x22)
			must(MsgVMSnapshotRevert, "first")
			holds(0x11, "after the first revert")
			write(0x33)
			must(MsgVMSnapshotRevert, "first")
			holds(0x11, "after the second revert to the same snapshot")

			write(0x44)
			must(MsgVMSnapshotCreate, "second")
			write(0x55)
			reply := must(MsgVMSnapshotRevert, "first")
			holds(0x11, "after going back past a newer snapshot")

			if !tc.keepsNewer {
				if !slices.Equal(reply.DiscardedSnapshots, []string{"second"}) {
					t.Fatalf("discarded = %v, want the newer snapshot named", reply.DiscardedSnapshots)
				}
				if _, err := readManifest("vm-1", "second"); err == nil {
					t.Fatal("the destroyed snapshot is still on record")
				}
				return
			}
			if len(reply.DiscardedSnapshots) != 0 {
				t.Fatalf("discarded %v on storage that keeps them", reply.DiscardedSnapshots)
			}
			must(MsgVMSnapshotRevert, "second")
			holds(0x44, "after returning to the newer snapshot")
			must(MsgVMSnapshotDelete, "second")
			must(MsgVMSnapshotRevert, "first")
			holds(0x11, "after deleting the newer snapshot")
		})
	}
}
