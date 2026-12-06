// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package main

// newDataRootFS refuses off Linux: the checks need openat2, uids and mountinfo, and a
// non-Linux agent never reports the data_root capability.
func newDataRootFS(string) (dataRootFS, error) {
	return nil, &dataRootOpError{Code: dataRootCodeUnsupported, Msg: "data roots need a Linux agent"}
}

// syncDir is a no-op where a directory handle cannot be fsynced.
func syncDir(string) error { return nil }
