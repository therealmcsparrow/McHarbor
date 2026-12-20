// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package stacks

import (
	"os/exec"
	"time"
)

// isolateCompose leaves the default cancel, which kills the docker CLI; without process groups
// WaitDelay is what bounds the wait for anything it started.
func isolateCompose(cmd *exec.Cmd, grace time.Duration) {
	cmd.WaitDelay = grace + 5*time.Second
}
