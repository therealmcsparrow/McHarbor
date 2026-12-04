// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"reflect"
	"testing"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

func TestSelectLocalMountsSkipsOverlayRootAndDedupes(t *testing.T) {
	info := `100 90 0:120 / / rw - overlay overlay rw,lowerdir=a
101 100 259:3 /mcharbor /app/data rw - ext4 /dev/sda3 rw
102 100 259:3 /docker /var/lib/docker rw - ext4 /dev/sda3 rw
103 100 8:17 / /data rw - xfs /dev/sdb1 rw
104 100 0:130 / /dev/shm rw - tmpfs shm rw
`
	var paths []string
	for _, m := range selectMounts(parseMountInfo(info)) {
		paths = append(paths, m.Path)
	}
	if want := []string{"/data", "/app/data"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("selected %v, want %v", paths, want)
	}
}

func TestUsageFromAgentStatsCarriesMounts(t *testing.T) {
	usage, err := usageFromAgentStats(coreagent.HostStatsPayload{
		Supported: true, FSTotal: 100, FSUsed: 10,
		Mounts: []coreagent.HostMount{
			{Path: "/", FSType: "ext4", Total: 100, Used: 10},
			{Path: "/data", FSType: "xfs", Total: 200, Used: 180, InodesTotal: 50, InodesUsed: 5},
			{Path: "/broken", FSType: "ext4", Total: 0, Used: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(usage.Mounts) != 2 {
		t.Fatalf("mounts = %+v, want the two with a size", usage.Mounts)
	}
	data := usage.Mounts[1]
	if data.Path != "/data" || data.Percent != 90 || data.InodesUsed != 5 {
		t.Fatalf("/data reading = %+v", data)
	}

	old, err := usageFromAgentStats(coreagent.HostStatsPayload{Supported: true, FSTotal: 100, FSUsed: 10})
	if err != nil || old.Mounts != nil || old.Total != 100 {
		t.Fatalf("an agent without mounts still reports root only: %+v %v", old, err)
	}
}
