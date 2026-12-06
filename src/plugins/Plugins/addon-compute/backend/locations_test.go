// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "testing"

func TestLocationTierOrderDataRootEnvironmentGlobalAgent(t *testing.T) {
	stored := Locations{VMPath: "/env/vm", DiskPath: "/env/ct"}
	global := Locations{VMPath: "/global/vm", DiskPath: "/global/ct", ImagePath: "/global/images"}
	agent := Locations{VMPath: "/agent/vm", DiskPath: "/agent/ct", ImagePath: "/agent/images"}

	cases := []struct {
		name               string
		dataRoot           string
		stored, global     Locations
		wantVM, wantVMFrom string
		wantCT, wantCTFrom string
		wantIm, wantImFrom string
	}{
		{
			name: "a data root wins over every other tier", dataRoot: "/srv/data",
			stored: stored, global: global,
			wantVM: "/srv/data/compute/vm", wantVMFrom: sourceDataRoot,
			wantCT: "/srv/data/compute/ct", wantCTFrom: sourceDataRoot,
			wantIm: "/srv/data/compute/images", wantImFrom: sourceDataRoot,
		},
		{
			name: "without a data root the environment wins over global", stored: stored, global: global,
			wantVM: "/env/vm", wantVMFrom: "environment",
			wantCT: "/env/ct", wantCTFrom: "environment",
			wantIm: "/global/images", wantImFrom: "global",
		},
		{
			name: "global wins over the agent default", global: global,
			wantVM: "/global/vm", wantVMFrom: "global",
			wantCT: "/global/ct", wantCTFrom: "global",
			wantIm: "/global/images", wantImFrom: "global",
		},
		{
			name:   "the agent default is the last tier",
			wantVM: "/agent/vm", wantVMFrom: "agent",
			wantCT: "/agent/ct", wantCTFrom: "agent",
			wantIm: "/agent/images", wantImFrom: "agent",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolve(tc.dataRoot, tc.stored, tc.global, agent, "env1")
			if got.VMPath != tc.wantVM || got.VMSource != tc.wantVMFrom ||
				got.DiskPath != tc.wantCT || got.DiskSource != tc.wantCTFrom ||
				got.ImagePath != tc.wantIm || got.ImageSource != tc.wantImFrom {
				t.Errorf("resolve = %+v", got)
			}
		})
	}
}

func TestDataRootLocationsJoinCleanly(t *testing.T) {
	got := dataRootLocations("/srv/data/")
	if got.VMPath != "/srv/data/compute/vm" || got.DiskPath != "/srv/data/compute/ct" ||
		got.ImagePath != "/srv/data/compute/images" {
		t.Errorf("dataRootLocations = %+v", got)
	}
	if empty := dataRootLocations(""); empty != (Locations{}) {
		t.Errorf("no root must name no location, got %+v", empty)
	}
}
