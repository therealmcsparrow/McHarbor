// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/compute/supervisor"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// listOnlySupervisor answers List with fixed units; the move check needs nothing else.
type listOnlySupervisor struct {
	units   []supervisor.UnitStatus
	listErr error
	lists   int
}

func (s *listOnlySupervisor) Start(context.Context, supervisor.UnitSpec) error { return nil }
func (s *listOnlySupervisor) Stop(context.Context, string) error               { return nil }
func (s *listOnlySupervisor) Kill(context.Context, string, int32) error        { return nil }
func (s *listOnlySupervisor) Status(context.Context, string) (supervisor.UnitStatus, error) {
	return supervisor.UnitStatus{}, supervisor.ErrNoUnit
}
func (s *listOnlySupervisor) List(context.Context, string) ([]supervisor.UnitStatus, error) {
	s.lists++
	return s.units, s.listErr
}
func (s *listOnlySupervisor) Reset(context.Context, string) error { return nil }
func (s *listOnlySupervisor) Subscribe(context.Context, string) (<-chan supervisor.UnitStatus, error) {
	return nil, errors.New("not supported")
}
func (s *listOnlySupervisor) Mode() string { return "test" }
func (s *listOnlySupervisor) Close() error { return nil }

// TestRunningVMsSeesGuestsNobodyNamed is the move backstop: the agent is never told which VMs the
// server knows, so it must find every live VM unit itself. A running unit (its monitor is not
// reachable here, so it reads as unknown, which still holds its disks) blocks a move; a stopped
// or crashed one, a system container and a foreign unit do not.
func TestRunningVMsSeesGuestsNobodyNamed(t *testing.T) {
	sup := &listOnlySupervisor{units: []supervisor.UnitStatus{
		{Name: supervisor.VMUnitName("d0runningvm000000000"), ActiveState: "active", SubState: "running", MainPID: 42},
		{Name: supervisor.VMUnitName("d0stoppedvm000000000"), ActiveState: "inactive", SubState: "dead", Result: "success"},
		{Name: supervisor.VMUnitName("d0crashedvm000000000"), ActiveState: "failed", SubState: "failed", Result: "signal"},
		{Name: supervisor.UnitPrefix + "ct-d0container00000000.service", ActiveState: "active", SubState: "running"},
		{Name: "sshd.service", ActiveState: "active", SubState: "running"},
	}}
	rt := &computeRuntime{vms: vm.NewManager(sup, nil, nil)}

	busy, err := rt.runningVMs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(busy, []string{"d0runningvm000000000"}) {
		t.Fatalf("busy = %v, want only the running VM", busy)
	}
	if sup.lists != 2 {
		t.Fatalf("listed units %d times, want 2 (find the ids, then their states)", sup.lists)
	}
}

// TestRunningVMsWithNoGuestsAndAFailedList: an idle host blocks nothing and asks once; a host whose
// units cannot be listed refuses the move rather than guessing it is safe.
func TestRunningVMsWithNoGuestsAndAFailedList(t *testing.T) {
	idle := &listOnlySupervisor{}
	rt := &computeRuntime{vms: vm.NewManager(idle, nil, nil)}
	if busy, err := rt.runningVMs(context.Background()); err != nil || len(busy) != 0 || idle.lists != 1 {
		t.Fatalf("idle host: busy %v, err %v, lists %d", busy, err, idle.lists)
	}

	broken := &listOnlySupervisor{listErr: errors.New("bus gone")}
	rt = &computeRuntime{vms: vm.NewManager(broken, nil, nil)}
	if _, err := rt.runningVMs(context.Background()); err == nil {
		t.Fatal("a failed unit list let the move through")
	}
}
