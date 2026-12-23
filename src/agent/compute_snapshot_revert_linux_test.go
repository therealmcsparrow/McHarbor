// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
	"github.com/therealmcsparrow/mcharbor-agent/compute/supervisor"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// noUnits is a host where no guest runs.
type noUnits struct{ supervisor.Supervisor }

func (noUnits) List(context.Context, string) ([]supervisor.UnitStatus, error) { return nil, nil }

func (noUnits) Status(context.Context, string) (supervisor.UnitStatus, error) {
	return supervisor.UnitStatus{}, supervisor.ErrNoUnit
}

func qemuTool(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput() //nolint:gosec // fixed tools on the test's own files
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// TestAGuestGoesBackToItsFirstSnapshot walks real disks through the case an operator hit: one
// snapshot, changes after it, and back, more than once and from a later snapshot too.
func TestAGuestGoesBackToItsFirstSnapshot(t *testing.T) {
	for _, tool := range []string{"qemu-img", "qemu-io"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	for _, format := range []string{"qcow2", "raw"} {
		t.Run(format, func(t *testing.T) {
			ctx := context.Background()
			old := vm.RuntimeRoot()
			vm.SetRuntimeRoot(t.TempDir())
			t.Cleanup(func() { vm.SetRuntimeRoot(old) })

			pool := t.TempDir()
			disk := filepath.Join(pool, "vm-1", "disk-0."+format)
			if err := os.MkdirAll(filepath.Dir(disk), 0o700); err != nil {
				t.Fatal(err)
			}
			qemuTool(t, "qemu-img", "create", "-f", format, disk, "4M")

			rt := &computeRuntime{
				logger: slog.New(slog.DiscardHandler),
				vms:    vm.NewManager(noUnits{}, func(vm.Event) {}, func(vm.State) {}),
				pools:  storage.NewRegistry(storage.NewDirDriver()),
			}
			current := disk
			imageFormat := func() string {
				if strings.Contains(qemuTool(t, "qemu-img", "info", current), "\nfile format: raw") {
					return "raw"
				}
				return "qcow2"
			}
			write := func(pattern string) {
				qemuTool(t, "qemu-io", "-f", imageFormat(), "-c", "write -P "+pattern+" 0 64k", current)
			}
			holds := func(pattern, when string) {
				t.Helper()
				out := qemuTool(t, "qemu-io", "-f", imageFormat(), "-c", "read -P "+pattern+" 0 64k", current)
				if strings.Contains(out, "verification failed") {
					t.Fatalf("%s: the disk does not hold %s\n%s", when, pattern, out)
				}
			}
			call := func(kind, name string) {
				t.Helper()
				var reply VMPayload
				req := &VMPayload{VMID: "vm-1", SnapshotName: name, Spec: &VMSpec{Disks: []VMDiskSpec{{
					DiskID: "d0", PoolID: "p", PoolBackend: storage.BackendDir, PoolTarget: pool, VolumePath: current, Format: format,
				}}}}
				if err := rt.handleVMSnapshot(ctx, kind, req, &reply); err != nil {
					t.Fatalf("%s %s: %v", kind, name, err)
				}
				for _, moved := range reply.Disks {
					current = moved.VolumePath
				}
			}

			write("0x11")
			call(MsgVMSnapshotCreate, "first")
			write("0x22")
			call(MsgVMSnapshotRevert, "first")
			holds("0x11", "after the first revert")

			write("0x33")
			call(MsgVMSnapshotCreate, "second")
			write("0x44")
			call(MsgVMSnapshotRevert, "first")
			holds("0x11", "after going back past a later snapshot")

			call(MsgVMSnapshotRevert, "second")
			holds("0x33", "after returning to the later snapshot")
			call(MsgVMSnapshotRevert, "first")
			holds("0x11", "after the last revert")
		})
	}
}
