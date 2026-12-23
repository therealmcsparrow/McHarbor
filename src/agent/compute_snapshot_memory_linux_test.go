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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/compute/capability"
	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
	"github.com/therealmcsparrow/mcharbor-agent/compute/supervisor"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// processes runs units as plain child processes, emulated instead of under KVM, so a real
// QEMU can be driven where there is neither systemd nor hardware support.
type processes struct {
	supervisor.Supervisor
	mu    sync.Mutex
	units map[string]*exec.Cmd
	done  map[string]chan struct{}
	log   string
}

func (p *processes) Start(_ context.Context, spec supervisor.UnitSpec) error {
	argv := slices.Clone(spec.Argv)
	for i, arg := range argv {
		argv[i] = strings.Replace(arg, "accel=kvm", "accel=tcg", 1)
		if i > 0 && argv[i-1] == "-cpu" {
			argv[i] = "qemu64"
		}
	}
	out, err := os.OpenFile(p.log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the test's own command line
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := cmd.Wait(); err != nil {
			slog.Debug("guest process ended", "error", err)
		}
		if err := out.Close(); err != nil {
			slog.Debug("closing the guest log", "error", err)
		}
	}()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.units[spec.Name], p.done[spec.Name] = cmd, done
	return nil
}

func (p *processes) running(name string) bool {
	p.mu.Lock()
	done, ok := p.done[name]
	p.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case <-done:
		return false
	default:
		return true
	}
}

func (p *processes) Stop(_ context.Context, name string) error {
	if !p.running(name) {
		return nil
	}
	p.mu.Lock()
	cmd, done := p.units[name], p.done[name]
	p.mu.Unlock()
	if err := cmd.Process.Kill(); err != nil && p.running(name) {
		return err
	}
	<-done
	return nil
}

func (p *processes) Status(_ context.Context, name string) (supervisor.UnitStatus, error) {
	if !p.running(name) {
		return supervisor.UnitStatus{}, supervisor.ErrNoUnit
	}
	return supervisor.UnitStatus{Name: name, LoadState: "loaded", ActiveState: "active", SubState: "running"}, nil
}

func (p *processes) List(ctx context.Context, _ string) ([]supervisor.UnitStatus, error) {
	var out []supervisor.UnitStatus
	p.mu.Lock()
	names := make([]string, 0, len(p.units))
	for name := range p.units {
		names = append(names, name)
	}
	p.mu.Unlock()
	for _, name := range names {
		if status, err := p.Status(ctx, name); err == nil {
			out = append(out, status)
		}
	}
	return out, nil
}

func (*processes) Reset(context.Context, string) error { return nil }

// tickingDisk is a boot sector that counts timer ticks, 18 a second, at address 0x500: a
// guest whose memory shows whether it was resumed or booted.
func tickingDisk(t *testing.T, path string) {
	t.Helper()
	image := make([]byte, 4<<20)
	copy(image, []byte{
		0x31, 0xc0, 0x8e, 0xd8, // ds = 0
		0x66, 0xc7, 0x06, 0x00, 0x05, 0, 0, 0, 0, // [0x500] = 0
		0xfb,                         // sti
		0xf4,                         // hlt
		0x66, 0xff, 0x06, 0x00, 0x05, // [0x500]++
		0xeb, 0xf8, // back to hlt
	})
	image[510], image[511] = 0x55, 0xaa
	if err := os.WriteFile(path, image, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestASnapshotWithMemoryResumesTheGuest runs a real QEMU through what the screen promises:
// going back to a snapshot with memory continues where the guest was. A guest whose hardware
// changed since is booted instead, and says so.
func TestASnapshotWithMemoryResumesTheGuest(t *testing.T) {
	qemu, err := exec.LookPath("qemu-system-x86_64")
	if err != nil {
		t.Skip("qemu-system-x86_64 is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	old := vm.RuntimeRoot()
	// Short on purpose: a unix socket path has room for 108 characters.
	root, err := os.MkdirTemp("/tmp", "mch")
	if err != nil {
		t.Fatal(err)
	}
	vm.SetRuntimeRoot(root)
	t.Cleanup(func() {
		vm.SetRuntimeRoot(old)
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})

	pool := t.TempDir()
	disk := filepath.Join(pool, "disk-0.raw")
	tickingDisk(t, disk)
	units := &processes{units: map[string]*exec.Cmd{}, done: map[string]chan struct{}{}, log: filepath.Join(pool, "qemu.log")}
	rt := &computeRuntime{
		logger: slog.New(slog.DiscardHandler),
		vms:    vm.NewManager(units, func(vm.Event) {}, func(vm.State) {}),
		pools:  storage.NewRegistry(storage.NewDirDriver()),
	}
	useQEMU(rt, qemu)

	current, format := disk, "raw"
	memoryMB := int64(64)
	call := func(run func(*VMPayload, *VMPayload) error, req VMPayload) VMPayload {
		t.Helper()
		req.VMID = "vm-1"
		req.Spec = &VMSpec{
			Name: "ticker", UUID: "6f1c1f5e-3f1c-4a52-9d0e-6b1c0c7a1a11", VCPUs: 1, MemoryMB: memoryMB, MachineType: "q35", Firmware: "bios",
			Disks: []VMDiskSpec{{DiskID: "d0", Bus: "virtio-blk", PoolID: "p", PoolBackend: storage.BackendDir, PoolTarget: pool, VolumePath: current, Format: format}},
		}
		var reply VMPayload
		if err := run(&req, &reply); err != nil {
			text, readErr := os.ReadFile(units.log)
			t.Fatalf("%v\nqemu: %s %v", err, text, readErr)
		}
		for _, moved := range reply.Disks {
			current, format = moved.VolumePath, moved.Format
		}
		return reply
	}
	start := func(req, reply *VMPayload) error { return rt.startVMRequest(ctx, req, reply) }
	snapshot := func(kind string) func(*VMPayload, *VMPayload) error {
		return func(req, reply *VMPayload) error { return rt.handleVMSnapshot(ctx, kind, req, reply) }
	}
	ticks := func() int64 {
		t.Helper()
		monitor, err := rt.vms.Monitor(ctx, "vm-1")
		if err != nil {
			t.Fatal(err)
		}
		var out string
		if err := monitor.RunInto(ctx, "human-monitor-command", map[string]any{"command-line": "xp /1dw 0x500"}, &out); err != nil {
			t.Fatal(err)
		}
		_, value, _ := strings.Cut(strings.TrimSpace(out), ": ")
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			t.Fatalf("reading %q: %v", out, err)
		}
		return n
	}
	runTo := func(want int64) int64 {
		t.Helper()
		for {
			if n := ticks(); n >= want {
				return n
			}
			select {
			case <-ctx.Done():
				t.Fatalf("the guest never counted to %d", want)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	stop := func() {
		t.Helper()
		if err := rt.vms.Stop(ctx, "vm-1"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if err := units.Stop(context.Background(), supervisor.VMUnitName("vm-1")); err != nil {
			t.Error(err)
		}
	})

	call(start, VMPayload{})
	runTo(150)
	call(snapshot(MsgVMSnapshotCreate), VMPayload{SnapshotName: "warm", WithMemory: true})
	taken := ticks()
	later := runTo(taken + 100)
	stop()

	call(snapshot(MsgVMSnapshotRevert), VMPayload{SnapshotName: "warm"})
	reply := call(start, VMPayload{SnapshotName: "warm", WithMemory: true})
	resumed := ticks()
	if reply.ErrorCode != "" || resumed < 150 || resumed >= later {
		t.Fatalf("resumed at %d with code %q, want between 150 and %d", resumed, reply.ErrorCode, later)
	}
	runTo(resumed + 10)
	stop()

	// The snapshot is still whole: going back a second time resumes again.
	call(snapshot(MsgVMSnapshotRevert), VMPayload{SnapshotName: "warm"})
	reply = call(start, VMPayload{SnapshotName: "warm", WithMemory: true})
	if n := ticks(); reply.ErrorCode != "" || n < 150 || n >= later {
		t.Fatalf("second time at %d with code %q", n, reply.ErrorCode)
	}
	stop()

	call(snapshot(MsgVMSnapshotRevert), VMPayload{SnapshotName: "warm"})
	memoryMB = 96
	reply = call(start, VMPayload{SnapshotName: "warm", WithMemory: true})
	if reply.ErrorCode != memoryStateUnusable {
		t.Fatalf("code %q for a guest whose memory size changed, want %q", reply.ErrorCode, memoryStateUnusable)
	}
	if n := ticks(); n >= 150 {
		t.Fatalf("the changed guest counted from %d, want a fresh boot", n)
	}
	runTo(5)
}

// useQEMU makes the runtime believe the host probe found this QEMU.
func useQEMU(rt *computeRuntime, path string) {
	rt.probedAt = time.Now()
	rt.capability = &capability.Report{QEMUBinaries: []capability.QEMUBinary{{Path: path, Arch: "x86_64", KVMAccel: true}}}
}
