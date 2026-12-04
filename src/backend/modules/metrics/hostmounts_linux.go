// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package metrics

import (
	"os"

	"golang.org/x/sys/unix"
)

// readLocalMounts reads the filesystems McHarbor's own process can see. Inside the
// container that is the bind mounts (data dir, Docker data root) rather than the
// whole host, which is the part of the host McHarbor writes to.
func readLocalMounts() []HostMountUsage {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []HostMountUsage
	for _, m := range selectMounts(parseMountInfo(string(data))) {
		var st unix.Statfs_t
		if err := unix.Statfs(m.Path, &st); err != nil {
			continue
		}
		bsize := int64(st.Bsize)
		total := int64(st.Blocks) * bsize
		if bsize <= 0 || total <= 0 {
			continue
		}
		used := max(total-int64(st.Bavail)*bsize, 0)
		mount := HostMountUsage{Path: m.Path, FSType: m.FSType, Total: total, Used: used, Percent: float64(used) / float64(total) * 100}
		if st.Files > 0 {
			mount.InodesTotal = int64(st.Files)
			mount.InodesUsed = max(int64(st.Files)-int64(st.Ffree), 0)
		}
		out = append(out, mount)
	}
	return out
}
