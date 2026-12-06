// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import "testing"

func TestComputeRootDefaultsFollowTheDataRoot(t *testing.T) {
	free := func(string) bool { return false }
	got := computeDefaultRoots(ComputeRoots{}, "/mnt/tank", free)
	want := ComputeRoots{VMRoot: "/mnt/tank/compute/vm", CTRoot: "/mnt/tank/compute/ct", ImageRoot: "/mnt/tank/compute/images"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestComputeRootNoDataRootKeepsOldDefaults(t *testing.T) {
	got := computeDefaultRoots(ComputeRoots{}, "", func(string) bool { return false })
	if got != (ComputeRoots{}) {
		t.Fatalf("got %+v, want zero", got)
	}
}

func TestComputeRootExplicitLocationWins(t *testing.T) {
	stored := ComputeRoots{VMRoot: "/san/vm"}
	got := computeDefaultRoots(stored, "/mnt/tank", func(string) bool { return false })
	if got.VMRoot != "/san/vm" || got.CTRoot != "/mnt/tank/compute/ct" {
		t.Fatalf("got %+v", got)
	}
}

func TestComputeRootLegacyFolderInUseIsKept(t *testing.T) {
	inUse := func(p string) bool { return p == "/var/lib/mcharbor/compute/vm" }
	got := computeDefaultRoots(ComputeRoots{}, "/mnt/tank", inUse)
	if got.VMRoot != "" || got.CTRoot == "" {
		t.Fatalf("got %+v", got)
	}
}
