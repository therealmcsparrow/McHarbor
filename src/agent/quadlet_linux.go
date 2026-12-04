// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
)

// newQuadletExecutor returns the executor for this host's quadlet directory: the system one
// when the agent runs as root, the agent user's own under `systemctl --user` otherwise. A
// container agent is refused, since it would write into its own file system.
func newQuadletExecutor() (*quadletExecutor, error) {
	if !hostServicesCapable() {
		return nil, errors.New("quadlets need a native agent on a host running systemd")
	}
	if os.Geteuid() == 0 {
		return &quadletExecutor{dir: "/etc/containers/systemd", run: runHostCommand}, nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("quadlets: the agent user has no home directory for rootless units")
		}
		base = filepath.Join(home, ".config")
	}
	return &quadletExecutor{dir: filepath.Join(base, "containers", "systemd"), user: true, run: runHostCommand}, nil
}
