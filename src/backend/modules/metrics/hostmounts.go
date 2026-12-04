// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"sort"
	"strconv"
	"strings"
)

// maxHostMounts bounds the list a host reports. A ZFS host mounts one dataset per
// guest, and a reading per dataset would grow the stats frame without limit.
const maxHostMounts = 32

// mountInfo is one /proc/self/mountinfo line, reduced to what a usage reading needs.
type mountInfo struct {
	Device string
	Path   string
	FSType string
}

// pseudoFSTypes never hold operator data: kernel views, memory-backed scratch, the
// container's own layered root and read-only media that always reads as full.
var pseudoFSTypes = map[string]bool{
	"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true, "tmpfs": true, "ramfs": true,
	"overlay": true, "aufs": true, "squashfs": true, "nsfs": true, "cgroup": true, "cgroup2": true,
	"securityfs": true, "debugfs": true, "tracefs": true, "configfs": true, "fusectl": true,
	"pstore": true, "bpf": true, "mqueue": true, "hugetlbfs": true, "autofs": true,
	"binfmt_misc": true, "rpc_pipefs": true, "efivarfs": true, "selinuxfs": true, "nfsd": true,
	"iso9660": true, "udf": true, "fuse.lxcfs": true, "fuse.gvfsd-fuse": true, "fuse.portal": true,
	"fuse.snapfuse": true, "shm": true,
}

// networkFSTypes are skipped because statfs on an unreachable server blocks the caller
// for as long as the mount's own timeout, which would stall every host stats reply.
var networkFSTypes = map[string]bool{
	"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true, "9p": true,
	"ceph": true, "glusterfs": true, "fuse.sshfs": true, "fuse.glusterfs": true, "fuse.rclone": true,
}

// parseMountInfo reads mountinfo text. A malformed line is skipped rather than failing
// the whole list, because one odd mount must not hide every other disk.
func parseMountInfo(data string) []mountInfo {
	var out []mountInfo
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 6 || len(fields) < sep+2 {
			continue
		}
		out = append(out, mountInfo{
			Device: fields[2],
			Path:   unescapeMountPath(fields[4]),
			FSType: fields[sep+1],
		})
	}
	return out
}

// unescapeMountPath undoes the kernel's octal escaping of space, tab, newline and
// backslash in a mount point.
func unescapeMountPath(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// selectMounts drops pseudo and network filesystems and keeps one mount per device,
// the shortest path, so a bind mount of a disk already listed is not read twice.
func selectMounts(in []mountInfo) []mountInfo {
	byDevice := map[string]mountInfo{}
	for _, m := range in {
		if pseudoFSTypes[m.FSType] || networkFSTypes[m.FSType] || !strings.HasPrefix(m.Path, "/") {
			continue
		}
		if strings.HasPrefix(m.Path, "/proc/") || strings.HasPrefix(m.Path, "/sys/") || strings.HasPrefix(m.Path, "/dev/") {
			continue
		}
		if kept, ok := byDevice[m.Device]; ok && !shorterMountPath(m.Path, kept.Path) {
			continue
		}
		byDevice[m.Device] = m
	}
	out := make([]mountInfo, 0, len(byDevice))
	for _, m := range byDevice {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return shorterMountPath(out[i].Path, out[j].Path) })
	if len(out) > maxHostMounts {
		out = out[:maxHostMounts]
	}
	return out
}

// shorterMountPath orders mount points shortest first, then by name, so "/" leads and
// the pick between bind mounts of one device does not depend on map order.
func shorterMountPath(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}
