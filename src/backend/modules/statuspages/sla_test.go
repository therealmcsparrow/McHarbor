// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

// TestTargetsReachThePublicOnlyWhenSwitchedOn: a target is an internal promise until the
// operator puts it on the page, so with the switch off it is not even read.
func TestTargetsReachThePublicOnlyWhenSwitchedOn(t *testing.T) {
	svc, rd := withSources(t)
	ctx := context.Background()
	today := utcDay(svc.now())
	rd.health = map[string]availabilityread.Health{"g1": {Current: "up", Days: []availabilityread.Day{{Date: today, UpSeconds: 3000, DownSeconds: 61, DegradedSeconds: 120}}}}
	rd.sla = map[string]availabilityread.SLA{"g1": {Uptime: &availabilityread.Allowance{Target: 99.9, Percent: 98.0123456, AllowedSeconds: 2592, UsedSeconds: 2593}}}
	in := pluginInput("thing", "g1")
	page, err := svc.Create(ctx, in, "op", "u1")
	if err != nil {
		t.Fatal(err)
	}
	out, err := svc.Preview(ctx, page.ID, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if out.Components[0].SLA != nil || rd.slaCalls != 0 {
		t.Fatalf("targets left the server with the switch off: %+v, %d reads", out.Components[0].SLA, rd.slaCalls)
	}
	last := out.Components[0].Days[uptimeWindowDays-1]
	if last.DownMinutes == nil || *last.DownMinutes != 2 || *last.DegradedMinutes != 2 {
		t.Fatalf("today = %+v, want 2 minutes down (61 s rounded up) and 2 degraded", last)
	}

	in.ShowTargets = true
	if _, _, err := svc.Update(ctx, page.ID, in, "u1"); err != nil {
		t.Fatal(err)
	}
	if out, err = svc.Preview(ctx, page.ID, "u1"); err != nil {
		t.Fatal(err)
	}
	got := out.Components[0].SLA
	if got == nil || got.Uptime == nil || got.Availability != nil {
		t.Fatalf("sla = %+v, want the uptime figure alone", got)
	}
	if got.Uptime.Met || got.Uptime.AllowedMinutes != 43 || got.Uptime.UsedMinutes != 44 || got.Uptime.Percent != 98.012 {
		t.Fatalf("uptime allowance = %+v", got.Uptime)
	}
}

// TestAStackHasNoTargetAndNoMinutes: a stack is several containers, so nothing is read for it.
func TestAStackHasNoTargetAndNoMinutes(t *testing.T) {
	if refs := refsOf([]Target{{Index: 0, Kind: KindStack, Ref: "web"}, {Index: 1, Kind: KindContainer, Ref: "db"}}); len(refs) != 1 || refs[0].Index != 1 {
		t.Fatalf("refs = %+v, want the container alone, at its own position", refs)
	}
}

// TestHistoryFillsOnlyWhatTheSamplesMiss: a sampled day and a known state stand as sampled.
func TestHistoryFillsOnlyWhatTheSamplesMiss(t *testing.T) {
	health := []TargetHealth{
		{Index: 0, Current: "down", Days: []DaySample{{Date: "2026-12-01", Samples: 10, Running: 5}}},
		{Index: 1, Current: "unknown"},
	}
	day := func(date string) availabilityread.Day { return availabilityread.Day{Date: date, UpSeconds: 100} }
	got := fillGaps(health, []availabilityread.Health{
		{Index: 0, Current: "up", Days: []availabilityread.Day{day("2026-12-01"), day("2026-12-02")}},
		{Index: 1, Current: "up", Days: []availabilityread.Day{day("2026-12-02")}},
		{Index: 2, Current: "degraded"},
	})
	if len(got) != 3 || got[0].Current != "down" || len(got[0].Days) != 2 || got[0].Days[0].Running != 5 {
		t.Fatalf("sampled container = %+v", got[0])
	}
	if got[1].Current != "up" || len(got[1].Days) != 1 || got[2].Current != "degraded" {
		t.Fatalf("unsampled containers = %+v %+v", got[1], got[2])
	}
}
