// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"errors"
	"log/slog"
	"os/exec"
	"syscall"
	"time"
)

// composeCancelGrace is how long a cancelled compose gets to stop after SIGTERM before its
// process group is killed; the host waits a little longer for the result.
const composeCancelGrace = 10 * time.Second

// isolateCompose puts compose in its own process group, so a cancel reaches the compose plugin
// the docker CLI starts and not only the CLI: SIGTERM to the group, SIGKILL after grace.
// WaitDelay bounds the wait for pipes a straggler still holds, so Wait always reaps.
func isolateCompose(cmd *exec.Cmd, grace time.Duration) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pgid := cmd.Process.Pid
		err := syscall.Kill(-pgid, syscall.SIGTERM)
		time.AfterFunc(grace, func() { killComposeGroup(pgid) })
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
	cmd.WaitDelay = grace + 5*time.Second
}

// killComposeGroup sends SIGKILL to what is left of the group; a group already gone is fine.
func killComposeGroup(pgid int) {
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		slog.Warn("killing a cancelled compose process group failed", "pgid", pgid, "error", err)
	}
}
