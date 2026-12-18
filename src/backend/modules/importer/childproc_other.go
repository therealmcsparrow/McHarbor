// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package importer

import "os/exec"

// isolateChild leaves the child as it is: exec.CommandContext kills it on timeout, which is the
// bound on platforms without process groups or Pdeathsig.
func isolateChild(*exec.Cmd) {}

// runChild starts and waits for the child; without Pdeathsig no thread needs pinning.
func runChild(cmd *exec.Cmd) error { return cmd.Run() }

// limitChildAddressSpace has no portable equivalent off Linux; the timeout bounds the child.
func limitChildAddressSpace(uint64) {}
