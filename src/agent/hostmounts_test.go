// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

const mountInfoFixture = `22 28 0:21 / /sys rw,nosuid,nodev,noexec,relatime shared:7 - sysfs sysfs rw
23 28 0:22 / /proc rw,nosuid,nodev,noexec,relatime shared:13 - proc proc rw
28 1 259:2 / / rw,relatime shared:1 - ext4 /dev/nvme0n1p2 rw,errors=remount-ro
30 28 0:25 / /run rw,nosuid,nodev,noexec,relatime shared:9 - tmpfs tmpfs rw,size=3276800k
41 28 259:3 / /var/lib/docker rw,relatime shared:30 - xfs /dev/nvme0n1p3 rw,attr2,inode64
42 28 259:3 / /srv/docker\040data rw,relatime shared:30 - xfs /dev/nvme0n1p3 rw
43 28 8:17 / /data rw,relatime shared:31 - ext4 /dev/sdb1 rw
44 28 0:50 / /mnt/backup rw,relatime shared:32 - nfs4 nas:/backup rw,vers=4.2
45 28 7:3 / /snap/core/1 ro,nodev,relatime shared:33 - squashfs /dev/loop3 ro
46 41 0:55 / /var/lib/docker/overlay2/abc/merged rw,relatime - overlay overlay rw,lowerdir=x
47 28 0:60 / /tank/vms rw,xattr shared:40 - zfs tank/vms rw
48 28 11:0 / /media/cdrom ro,relatime - iso9660 /dev/sr0 ro
garbage line without separator
`

func TestParseMountInfoReadsDevicePathAndType(t *testing.T) {
	got := parseMountInfo(mountInfoFixture)
	if len(got) != 12 {
		t.Fatalf("parsed %d mounts, want 12 (the malformed line skipped)", len(got))
	}
	want := mountInfo{Device: "259:3", Path: "/srv/docker data", FSType: "xfs"}
	if got[5] != want {
		t.Fatalf("escaped mount point: got %+v, want %+v", got[5], want)
	}
}

func TestSelectMountsFiltersPseudoAndNetworkAndDedupesByDevice(t *testing.T) {
	got := selectMounts(parseMountInfo(mountInfoFixture))
	var paths []string
	for _, m := range got {
		paths = append(paths, m.Path)
	}
	want := []string{"/", "/data", "/tank/vms", "/var/lib/docker"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("selected %v, want %v", paths, want)
	}
}

func TestSelectMountsCapsTheList(t *testing.T) {
	var in []mountInfo
	for i := 0; i < maxHostMounts+10; i++ {
		in = append(in, mountInfo{Device: "0:" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Path: "/tank/d" + string(rune('a'+i%26)) + string(rune('a'+i/26)), FSType: "zfs"})
	}
	if got := selectMounts(in); len(got) != maxHostMounts {
		t.Fatalf("kept %d mounts, want the cap %d", len(got), maxHostMounts)
	}
}

func TestHostStatsMountsRoundTrip(t *testing.T) {
	with := HostStatsPayload{Supported: true, FSTotal: 10, FSUsed: 5, Mounts: []HostMount{
		{Path: "/data", FSType: "ext4", Device: "8:17", Total: 100, Used: 40, InodesTotal: 10, InodesUsed: 2},
	}}
	raw, err := json.Marshal(with)
	if err != nil {
		t.Fatal(err)
	}
	var back HostStatsPayload
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, with) {
		t.Fatalf("round trip lost data: %+v", back)
	}

	var old HostStatsPayload
	if err := json.Unmarshal([]byte(`{"cpuPercent":1,"fsTotal":10,"fsUsed":5,"supported":true}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.Mounts != nil || old.FSTotal != 10 {
		t.Fatalf("an older agent's payload must parse with no mounts: %+v", old)
	}
	raw, err = json.Marshal(HostStatsPayload{Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"cpuPercent":0,"memUsed":0,"load1":0,"load5":0,"load15":0,"uptime":0,"fsTotal":0,"fsUsed":0,"supported":true}` {
		t.Fatalf("an empty mount list must be omitted from the wire: %s", raw)
	}
}
