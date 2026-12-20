// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"strings"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// TestStoredLogWindowAdvancesPastLinesSharingOneTimestamp: more lines than the cap share one
// timestamp, so the resume point needs an offset as well as a time or each run reads the same lines.
func TestStoredLogWindowAdvancesPastLinesSharingOneTimestamp(t *testing.T) {
	base := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	store := &pagedLogStore{}
	for i := 0; i < 5; i++ {
		store.lines = append(store.lines, StoredLine{Time: base, Line: "same" + string(rune('0'+i))})
	}
	stored := &storedService{
		plugins: store,
		store: func() (plugincaps.Capability, bool) {
			return plugincaps.Capability{Plugin: "loki", Routes: map[string]string{"query": "/api/loki/query"}}, true
		},
	}
	now := base.Add(time.Hour)
	src := storedLeakSource{stored: stored, now: func() time.Time { return now }, maxLines: 2}
	cursors := map[string]string{}
	scope := leakscanc.Scope{
		Cursor:    func(_ context.Context, k string) string { return cursors[k] },
		SetCursor: func(_ context.Context, k, v string) error { cursors[k] = v; return nil },
	}
	reads := map[string]int{}
	emit := func(c leakscanc.Chunk) error {
		for _, l := range store.lines {
			if strings.Contains(string(c.Text), l.Line) {
				reads[l.Line]++
			}
		}
		return nil
	}
	for run := 0; run < 6; run++ {
		if err := src.scanEnvironments(context.Background(), []string{"env1"}, scope, emit); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Minute)
	}
	if len(reads) != 5 {
		t.Fatalf("lines read across runs = %v, want all 5", reads)
	}
	for line, n := range reads {
		if n != 1 {
			t.Fatalf("%s read %d times, want once", line, n)
		}
	}
}

// TestWindowStateKeepsItsOffsetThroughTheCursor: the offset survives the string the cursor stores.
func TestWindowStateKeepsItsOffsetThroughTheCursor(t *testing.T) {
	base := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	in := windowState{start: base, until: base.Add(time.Hour), next: base.Add(2 * time.Hour), skip: 7}
	out, ok := parseWindow(in.String())
	if !ok || out.skip != 7 || !out.until.Equal(in.until) || !out.next.Equal(in.next) {
		t.Fatalf("round trip = %+v (%v)", out, ok)
	}
	old, ok := parseWindow(base.Format(time.RFC3339Nano) + "|" + base.Format(time.RFC3339Nano) + "|" + base.Format(time.RFC3339Nano))
	if !ok || old.skip != 0 {
		t.Fatalf("a three-part cursor from an earlier build parses as %+v (%v)", old, ok)
	}
}
