// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDirCandidateUsesActiveDataRoot(t *testing.T) {
	root := t.TempDir()
	det := NewDirDriverAt(func() string { return root }).Detect(context.Background())
	if len(det.Candidates) == 0 {
		t.Fatal("no candidates")
	}
	if got, want := det.Candidates[0].Target, filepath.Join(root, "compute"); got != want {
		t.Fatalf("first candidate = %q, want %q", got, want)
	}
}

func TestDirCandidateWithoutRootKeepsLegacyDefault(t *testing.T) {
	for _, d := range []Driver{NewDirDriver(), NewDirDriverAt(func() string { return "" })} {
		for _, c := range d.Detect(context.Background()).Candidates {
			if c.Target != "/var/lib/mcharbor/compute" && c.Target != "/var/lib/mcharbor" {
				t.Fatalf("unexpected candidate %q", c.Target)
			}
		}
	}
}

func TestDirCandidateTargets(t *testing.T) {
	got := dirCandidateTargets("/mnt/tank")
	if len(got) == 0 || got[0] != "/mnt/tank/compute" {
		t.Fatalf("targets = %v", got)
	}
	if got := dirCandidateTargets(""); got[0] != "/var/lib/mcharbor/compute" {
		t.Fatalf("no root targets = %v", got)
	}
}
