// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package main

// newDataRootMover refuses off Linux: the copy engine needs openat2 confinement, xattrs and
// extent seeking, and a non-Linux agent never reports the data_root_move capability.
func newDataRootMover(string) (dataRootMover, error) {
	return nil, &dataRootOpError{Code: dataRootCodeUnsupported, Msg: "moving a data root needs a Linux agent"}
}

// verifyBoundRoots refuses off Linux, where no helper binds roots.
func verifyBoundRoots(string, []string) error {
	return &dataRootOpError{Code: dataRootCodeUnsupported, Msg: "--verify-bind needs a Linux agent"}
}
