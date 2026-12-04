// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package metrics

// readLocalMounts has no mount table to read off Linux, so the host reports root only.
func readLocalMounts() []HostMountUsage { return nil }
