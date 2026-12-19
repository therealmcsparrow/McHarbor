// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package importer

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// isolateChild puts the child in its own process group, so a timeout kills everything it
// started, and kills it if McHarbor itself dies first.
func isolateChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// runChild starts and waits for the child on one locked OS thread. Pdeathsig fires when the
// thread that started the child exits, not the process, so the thread must outlive the wait.
func runChild(cmd *exec.Cmd) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return cmd.Run()
}

// limitChildAddressSpace caps the child's virtual memory; a failure leaves the timeout as the bound.
func limitChildAddressSpace(bytes uint64) {
	if err := syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: bytes, Max: bytes}); err != nil {
		fmt.Fprintln(os.Stderr, "address-space limit not applied:", err)
	}
}
