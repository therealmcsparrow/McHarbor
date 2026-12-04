// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import "testing"

func TestCompareVersionsTable(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"v1.2.3", "1.2.3", 0},
		{"1.2.10", "1.2.9", 1},
		{"1.10", "1.9.9", 1},
		{"2.0", "10.0", -1},
		{"1.0.1", "1.0", 1},
		{"1.0.0-rc1", "1.0.0", -1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"1.0beta", "1.0", -1},
		{"1:1.0", "2.0", 1},
		{"0:2.0", "2.0", 0},
		{"2.17-r3", "2.17-r10", -1},
		{"3.0.2-0ubuntu1.10", "3.0.2-0ubuntu1.9", 1},
		{"1.2.3a", "1.2.3", -1},
		{"1.2.3.4", "1.2.3", 1},
		{"12345678901234567890123", "12345678901234567890122", 1},
		{"", "1.0", -1},
		{"abc", "abd", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

// TestCompareVersionsIsAnOrder checks antisymmetry and transitivity over
// every pair and triple of a mixed corpus, the properties a sort and the
// "below" filter both rely on.
func TestCompareVersionsIsAnOrder(t *testing.T) {
	corpus := []string{
		"", "0", "0.9", "1", "1.0", "1.0.0-alpha", "1.0.0-rc1", "1.0.0", "1.0.1", "1.0a",
		"1.2", "1.10", "2", "2.0.0-beta.1", "10", "1:0.1", "1.2.3-r0", "1.2.3-r1",
		"abc", "3.0.2-0ubuntu1.10", "3.0.2-0ubuntu1.9", "v2.5", "2.5.0",
	}
	for _, a := range corpus {
		if CompareVersions(a, a) != 0 {
			t.Fatalf("CompareVersions(%q, %q) != 0", a, a)
		}
		for _, b := range corpus {
			if CompareVersions(a, b) != -CompareVersions(b, a) {
				t.Fatalf("not antisymmetric for %q, %q", a, b)
			}
			for _, c := range corpus {
				if CompareVersions(a, b) < 0 && CompareVersions(b, c) < 0 && CompareVersions(a, c) >= 0 {
					t.Fatalf("not transitive: %q < %q < %q but not %q < %q", a, b, c, a, c)
				}
			}
		}
	}
}

func TestVersionBelow(t *testing.T) {
	if !VersionBelow("2.14.1", "2.15.0") {
		t.Fatal("2.14.1 should be below 2.15.0")
	}
	if VersionBelow("2.15.0", "2.15.0") {
		t.Fatal("a version is not below itself")
	}
	if !VersionBelow("anything", "") {
		t.Fatal("an empty limit matches every version")
	}
}
