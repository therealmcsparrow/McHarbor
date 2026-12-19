// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package importer

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
)

// TestChildIsolationOnLinux: the child gets its own process group, dies with McHarbor, a cancel
// kills the whole group, and runChild returns the child's own result.
func TestChildIsolationOnLinux(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), "true")
	isolateChild(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid || cmd.SysProcAttr.Pdeathsig != syscall.SIGKILL || cmd.Cancel == nil {
		t.Fatalf("isolation not applied: %+v", cmd.SysProcAttr)
	}
	if err := runChild(cmd); err != nil {
		t.Fatalf("runChild: %v", err)
	}
	failing := exec.CommandContext(context.Background(), "false")
	isolateChild(failing)
	if err := runChild(failing); err == nil {
		t.Fatal("runChild must return the child's failure")
	}
}
