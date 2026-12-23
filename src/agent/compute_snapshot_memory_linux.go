// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/compute/qmp"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// Codes a start answers with when a snapshot's memory could not be used and the guest was
// booted instead. The disks are the snapshot's either way.
const (
	memoryStateMissing  = "memory_state_missing"
	memoryStateUnusable = "memory_state_unusable"
)

// machineShape is what a saved memory state needs back exactly: QEMU refuses a state whose
// devices differ from the guest it is loaded into.
type machineShape struct {
	SPICE         bool `json:"spice"`
	HotplugLayout bool `json:"hotplugLayout"`
	Seed          bool `json:"seed"`
}

// runningShape reads the shape of a guest from what it was started with.
func runningShape(vmID string) machineShape {
	paths := vm.PathsFor(vmID)
	_, err := os.Stat(paths.SPICESocket)
	return machineShape{
		SPICE:         err == nil,
		HotplugLayout: vm.HasHotplugLayout(paths.ArgsFile),
		Seed:          vm.HasSeed(paths.ArgsFile),
	}
}

// startVMRequest boots a guest, or resumes it from the memory of the snapshot it was just
// reverted to when the server asks for that.
//
// The server asks only as the last step of a revert. The memory belongs to the disks as they
// were at that moment, so using it on any later start would corrupt the guest's filesystems.
func (rt *computeRuntime) startVMRequest(ctx context.Context, req *VMPayload, reply *VMPayload) error {
	if !req.WithMemory || req.SnapshotName == "" {
		return rt.startVM(ctx, req, reply)
	}
	err := rt.resumeFromSnapshot(ctx, req, reply)
	if err == nil {
		return nil
	}
	reply.ErrorCode = memoryStateUnusable
	if errors.Is(err, os.ErrNotExist) {
		reply.ErrorCode = memoryStateMissing
	}
	rt.logger.Warn("compute: the snapshot's memory could not be loaded; booting the guest instead",
		"vm", req.VMID, "snapshot", req.SnapshotName, "error", err)
	return rt.startVM(ctx, req, reply)
}

// resumeFromSnapshot starts QEMU waiting for a state and feeds it the saved memory. On an
// error nothing of the attempt is left running.
func (rt *computeRuntime) resumeFromSnapshot(ctx context.Context, req *VMPayload, reply *VMPayload) error {
	manifest, err := readManifest(req.VMID, req.SnapshotName)
	if err != nil {
		return err
	}
	if !manifest.WithMemory || manifest.MemoryFile == "" {
		return fmt.Errorf("compute: snapshot %s holds no memory: %w", manifest.Name, os.ErrNotExist)
	}
	if _, err := os.Stat(manifest.MemoryFile); err != nil {
		return fmt.Errorf("compute: the memory of snapshot %s: %w", manifest.Name, err)
	}

	err = rt.startVMWith(ctx, req, reply, func(spec *vm.Spec) {
		spec.IncomingURI = "defer"
		if manifest.Machine != nil {
			spec.SPICE = manifest.Machine.SPICE
			spec.LegacyLayout = !manifest.Machine.HotplugLayout
			spec.KeepSeed = manifest.Machine.Seed
		}
	})
	if err != nil {
		return err
	}
	loadCtx, cancel := context.WithTimeout(ctx, memorySaveTimeout)
	defer cancel()
	if err := rt.loadMemoryState(loadCtx, req.VMID, manifest.MemoryFile); err != nil {
		stopCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), computeQuickTimeout)
		defer stop()
		if stopErr := rt.vms.Stop(stopCtx, req.VMID); stopErr != nil {
			return errors.Join(err, stopErr)
		}
		rt.releaseGuestTaps(req.VMID)
		return err
	}
	return nil
}

func (rt *computeRuntime) loadMemoryState(ctx context.Context, vmID, file string) error {
	monitor, err := rt.vms.Monitor(ctx, vmID)
	if err != nil {
		return fmt.Errorf("compute: reaching the waiting guest: %w", err)
	}
	if err := monitor.MigrateIncoming(ctx, qmp.MemoryStateSource(file)); err != nil {
		return fmt.Errorf("compute: loading the saved memory: %w", err)
	}
	for {
		status, err := monitor.Status(ctx)
		if err != nil {
			return fmt.Errorf("compute: the guest did not accept the saved memory: %w", err)
		}
		if status.Status != "inmigrate" {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	// The memory was saved from a paused guest, so it comes back paused.
	if err := monitor.Resume(ctx); err != nil {
		return fmt.Errorf("compute: resuming the guest from its saved memory: %w", err)
	}
	return nil
}
