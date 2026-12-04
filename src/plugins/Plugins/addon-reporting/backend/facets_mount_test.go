// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// A mount subject becomes its own capacity row, kind "mount", keyed by its path, so
// the facet lists every disk beside the root filesystem rather than only the root.
func TestDockerCapacityRowsCarryEachMount(t *testing.T) {
	snap := &Snapshot{}
	snap.Capacity.Subjects = []capacitySubject{
		{SubjectKind: "rootfs", SubjectID: "env1", SubjectName: "/", UsedBytes: 10 << 30, TotalBytes: 100 << 30},
		{SubjectKind: "mount", SubjectID: "/mnt/media", SubjectName: "/mnt/media", UsedBytes: 300 << 30, TotalBytes: 500 << 30},
	}
	rows := dockerCapacity(snap, plugin.ReportFacetIdentity{})
	byID := map[string]plugin.ReportCapacityRow{}
	for _, r := range rows {
		if r.Resource == "disk" {
			byID[r.ID] = r
		}
	}
	m, ok := byID["/mnt/media"]
	if !ok || m.Kind != "mount" || m.Capacity != 500 || m.Used != 300 {
		t.Fatalf("mount row missing or wrong: %+v", byID)
	}
	if byID["env1"].Kind != "host" {
		t.Fatalf("the root filesystem row must stay a host row: %+v", byID["env1"])
	}
	if capacitySubjectKindLabel("mount") != "Mounted filesystem" {
		t.Fatal("mount kind label missing")
	}
}
