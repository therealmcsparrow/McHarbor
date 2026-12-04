// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func TestUpdatableRef(t *testing.T) {
	cases := []struct {
		in, repo, tag string
		ok            bool
	}{
		{"nginx", "nginx", "latest", true},
		{"nginx:1.27", "nginx", "1.27", true},
		{"ghcr.io/org/app:v2", "ghcr.io/org/app", "v2", true},
		{"registry.local:5000/app", "registry.local:5000/app", "latest", true},
		{"registry.local:5000/app:3", "registry.local:5000/app", "3", true},
		{"nginx@sha256:abc", "", "", false},
		{"nginx:1.27@sha256:abc", "", "", false},
		{"sha256:0123456789ab", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		repo, tag, ok := updatableRef(c.in)
		if repo != c.repo || tag != c.tag || ok != c.ok {
			t.Errorf("updatableRef(%q) = %q %q %v, want %q %q %v", c.in, repo, tag, ok, c.repo, c.tag, c.ok)
		}
	}
}

func TestMatchers(t *testing.T) {
	if !matchesList("*", "anything") || !matchesList("", "anything") {
		t.Fatal("* and empty must match everything")
	}
	if !matchesList("web, db", "db") || matchesList("web,db", "cache") {
		t.Fatal("comma list is matched name by name")
	}
	if !matchesList("app-*", "app-api") || matchesList("app-*", "web") {
		t.Fatal("globs match by path.Match")
	}
	if !matchesImage("nginx", "nginx:1.27") {
		t.Fatal("a bare repository matches any tag of it")
	}
	if !matchesImage("ghcr.io/org/*", "ghcr.io/org/app:v2") || matchesImage("docker.io/*", "ghcr.io/org/app:v2") {
		t.Fatal("image globs apply to the full reference")
	}
}

func TestCooldown(t *testing.T) {
	seen := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	g := PolicyGates{MinImageAgeHours: 24}
	if !inCooldown(g, seen, seen.Add(23*time.Hour)) {
		t.Fatal("23h after first sight is inside a 24h cooldown")
	}
	if inCooldown(g, seen, seen.Add(24*time.Hour)) {
		t.Fatal("exactly 24h after first sight the cooldown is over")
	}
	if inCooldown(PolicyGates{}, seen, seen) {
		t.Fatal("no cooldown configured means never in cooldown")
	}
	if got := cooldownUntil(g, seen); !got.Equal(seen.Add(24 * time.Hour)) {
		t.Fatalf("cooldownUntil = %v", got)
	}
}

// TestScanGateProperties checks the gate over random counts: off never refuses,
// an image no worse than the running one is never refused, and the high gate
// refuses everything the critical gate refuses.
func TestScanGateProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 5000; i++ {
		base := VulnCounts{Critical: rng.Intn(5), High: rng.Intn(5)}
		cand := VulnCounts{Critical: rng.Intn(5), High: rng.Intn(5)}
		if scanGateRefuses(ScanGateOff, base, cand) {
			t.Fatalf("off refused %+v -> %+v", base, cand)
		}
		crit := scanGateRefuses(ScanGateNoNewCritical, base, cand)
		high := scanGateRefuses(ScanGateNoNewHigh, base, cand)
		if crit != (cand.Critical > base.Critical) {
			t.Fatalf("no_new_critical wrong for %+v -> %+v", base, cand)
		}
		if crit && !high {
			t.Fatalf("no_new_high must refuse what no_new_critical refuses: %+v -> %+v", base, cand)
		}
		if cand.Critical <= base.Critical && cand.High <= base.High && high {
			t.Fatalf("no worse image refused: %+v -> %+v", base, cand)
		}
	}
}

func TestNormalizeGates(t *testing.T) {
	g, err := normalizeGates(PolicyGates{})
	if err != nil || g.ScanGate != ScanGateOff {
		t.Fatalf("empty gates = %+v, %v", g, err)
	}
	for _, bad := range []PolicyGates{{ScanGate: "maybe"}, {MinImageAgeHours: -1}, {MinImageAgeHours: MaxImageAgeHours + 1}} {
		if _, err := normalizeGates(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestNextSemverTag(t *testing.T) {
	tags := []string{"1.2", "1.10", "1.9", "2.0", "1.11-alpine", "v1.12", "1.12.1", "latest", "1.3"}
	cases := []struct {
		current, want string
		ok            bool
	}{
		{"1.2", "1.10", true},
		{"1.10", "", false},
		{"1.4-alpine", "1.11-alpine", true},
		{"v1.0", "v1.12", true},
		{"1.12.0", "1.12.1", true},
		{"16", "", false},
		{"latest", "", false},
	}
	for _, c := range cases {
		got, ok := nextSemverTag(c.current, tags)
		if got != c.want || ok != c.ok {
			t.Errorf("nextSemverTag(%q) = %q %v, want %q %v", c.current, got, ok, c.want, c.ok)
		}
	}
}

// TestNextSemverTagNeverLeavesTheMajor checks over random tag sets that a move
// keeps the major version and the shape and only ever goes up.
func TestNextSemverTagNeverLeavesTheMajor(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	suffixes := []string{"", "-alpine", "-slim"}
	for i := 0; i < 2000; i++ {
		var tags []string
		for j := 0; j < 20; j++ {
			tags = append(tags, fmt.Sprintf("%d.%d%s", rng.Intn(3), rng.Intn(20), suffixes[rng.Intn(3)]))
		}
		current := fmt.Sprintf("%d.%d%s", rng.Intn(3), rng.Intn(20), suffixes[rng.Intn(3)])
		next, ok := nextSemverTag(current, tags)
		if !ok {
			continue
		}
		a, _ := parseTagShape(current)
		b, _ := parseTagShape(next)
		if a.nums[0] != b.nums[0] || a.suffix != b.suffix || compareNums(b.nums, a.nums) <= 0 {
			t.Fatalf("%q -> %q leaves the major, the shape, or does not go up", current, next)
		}
	}
}
