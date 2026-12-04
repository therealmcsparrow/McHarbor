// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/capacity"
)

func TestMountReadingsOnePerMountBesideRoot(t *testing.T) {
	const gb = int64(1 << 30)
	usage := HostFSUsage{Path: "/", Total: 100 * gb, Used: 40 * gb, Mounts: []HostMountUsage{
		{Path: "/", Total: 100 * gb, Used: 40 * gb},
		{Path: "/mnt/media", Total: 500 * gb, Used: 300 * gb},
		{Path: "/mnt/empty", Total: 0},
	}}
	got := mountReadings("env1", usage)
	if len(got) != 1 {
		t.Fatalf("want 1 reading (root and zero-size mount dropped), got %d: %+v", len(got), got)
	}
	r := got[0]
	if r.SubjectKind != capacity.KindMount || r.SubjectID != "/mnt/media" || r.EnvironmentID != "env1" || r.UsedBytes != 300*gb {
		t.Fatalf("unexpected reading %+v", r)
	}
}

func TestMountReadingsDropsMountSharingTheRootDisk(t *testing.T) {
	const gb = int64(1 << 30)
	usage := HostFSUsage{Path: "/", Total: 100 * gb, Used: 40 * gb, Mounts: []HostMountUsage{
		{Path: "/data", Total: 100 * gb, Used: 40*gb + 1<<20},
		{Path: "/other", Total: 100 * gb, Used: 70 * gb},
	}}
	got := mountReadings("env1", usage)
	if len(got) != 1 || got[0].SubjectID != "/other" {
		t.Fatalf("a bind mount of the root disk must not alert twice, a different disk of equal size must stay: %+v", got)
	}
}
