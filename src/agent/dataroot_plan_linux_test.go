// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func planFixture(t *testing.T) *moveFixture {
	t.Helper()
	f := newMoveFixture(t)
	f.write(t, "one", strings.Repeat("a", 1000), 0o644)
	f.write(t, "sub/two", strings.Repeat("b", 3000), 0o644)
	if err := os.Link(f.src("one"), f.src("sub/one-again")); err != nil {
		t.Fatal(err)
	}
	sp, err := os.Create(f.src("sparse"))
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Truncate(32 << 20); err != nil {
		t.Fatal(err)
	}
	if err := sp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(f.src("pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/shadow", f.src("link")); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"busy", "empty"} {
		if err := os.MkdirAll(filepath.Join(f.from, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(f.to, "busy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.to, "busy", "x"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.to, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(f.from, "linked")); err != nil {
		t.Fatal(err)
	}
	return f
}

func runPlan(t *testing.T, s *dataRootState, b PlanBody) PlanResult {
	t.Helper()
	out := mustOp(t, s, OpPlan, b)
	var res PlanResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPlanMeasuresEachItemAndTheTarget(t *testing.T) {
	f := planFixture(t)
	s := moveState(t, f)
	old := dataRootProbeBytes
	dataRootProbeBytes = 4 << 20
	t.Cleanup(func() { dataRootProbeBytes = old })

	res := runPlan(t, s, PlanBody{From: f.from, To: f.to, Items: []PlanItem{
		{ID: "app", Rel: "app"}, {ID: "busy", Rel: "busy"}, {ID: "empty", Rel: "empty"},
		{ID: "gone", Rel: "gone"}, {ID: "linked", Rel: "linked"},
	}})
	byID := map[string]PlanItemResult{}
	for _, it := range res.Items {
		byID[it.ID] = it
	}
	app := byID["app"]
	if app.Bytes != 1000+3000+32<<20 {
		t.Errorf("bytes %d: a hard link must count once", app.Bytes)
	}
	if app.AllocBytes <= 0 || app.AllocBytes > 1<<20 {
		t.Errorf("allocated %d: sparse file measured dense or nothing measured", app.AllocBytes)
	}
	if app.Entries != 7 {
		t.Errorf("entries %d, want 7 (root, sub, one, two, one-again, sparse, link)", app.Entries)
	}
	if !slices.Equal(app.Skipped, []string{"pipe"}) || app.TargetExists || app.ErrorCode != "" {
		t.Errorf("app %+v", app)
	}
	if !byID["busy"].TargetExists || !byID["empty"].TargetExists {
		t.Errorf("targetExists busy %v empty %v", byID["busy"].TargetExists, byID["empty"].TargetExists)
	}
	if byID["gone"].ErrorCode != dataRootCodeMissing || byID["linked"].ErrorCode != dataRootCodeSymlinkInPath {
		t.Errorf("gone %+v linked %+v", byID["gone"], byID["linked"])
	}
	if res.FreeBytes <= 0 || res.FsType == "" || !res.SameFS || res.ThroughputBps <= 0 {
		t.Errorf("target free %d fs %q same %v throughput %d", res.FreeBytes, res.FsType, res.SameFS, res.ThroughputBps)
	}
	leftovers, err := filepath.Glob(filepath.Join(f.to, ".mcharbor-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("probe left %v (%v)", leftovers, err)
	}
}

func TestPlanProbeIsRemovedWhenCancelled(t *testing.T) {
	f := planFixture(t)
	m := f.m
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.probe(ctx, f.to, 4<<20); dataRootCodeOf(err) != dataRootCodeCancelled {
		t.Fatalf("cancelled probe: %v", err)
	}
	leftovers, err := filepath.Glob(filepath.Join(f.to, ".mcharbor-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("cancelled probe left %v (%v)", leftovers, err)
	}
}

func TestPlanRefusesOverlappingOrBadRoots(t *testing.T) {
	f := planFixture(t)
	s := moveState(t, f)
	for _, b := range []PlanBody{
		{From: f.from, To: f.from, Items: []PlanItem{{ID: "a", Rel: "app"}}},
		{From: f.from, To: filepath.Join(f.from, "app"), Items: []PlanItem{{ID: "a", Rel: "app"}}},
		{From: f.from, To: "relative", Items: []PlanItem{{ID: "a", Rel: "app"}}},
		{From: f.from, To: f.to, Items: []PlanItem{{ID: "a", Rel: "../app"}}},
		{From: f.from, To: "/etc", Items: []PlanItem{{ID: "a", Rel: "app"}}},
	} {
		if _, opErr := moveOp(t, s, OpPlan, b, nil); opErr == nil {
			t.Errorf("plan %s -> %s %v accepted", b.From, b.To, b.Items)
		}
	}
}
