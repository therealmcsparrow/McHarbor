// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package main

import "errors"

// newQuadletExecutor refuses: quadlets are a systemd generator, and systemd exists only on Linux.
func newQuadletExecutor() (*quadletExecutor, error) {
	return nil, errors.New("quadlets are only supported on Linux hosts running systemd")
}
