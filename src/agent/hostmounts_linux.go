// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"os"
	"syscall"
)

// readHostMounts reads every real filesystem this agent can see and its usage. A
// mount whose statfs fails is left out, so one unreadable mount never empties the list.
func readHostMounts() []HostMount {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []HostMount
	for _, m := range selectMounts(parseMountInfo(string(data))) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(m.Path, &st); err != nil {
			continue
		}
		bsize := int64(st.Bsize)
		total := int64(st.Blocks) * bsize
		if bsize <= 0 || total <= 0 {
			continue
		}
		used := max(total-int64(st.Bavail)*bsize, 0)
		mount := HostMount{Path: m.Path, FSType: m.FSType, Device: m.Device, Total: total, Used: used}
		if st.Files > 0 {
			mount.InodesTotal = int64(st.Files)
			mount.InodesUsed = max(int64(st.Files)-int64(st.Ffree), 0)
		}
		out = append(out, mount)
	}
	return out
}
