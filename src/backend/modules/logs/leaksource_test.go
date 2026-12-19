// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// fakeLogStore answers the query route; fail makes it refuse, and starts records each window start.
type fakeLogStore struct {
	fail   bool
	starts []time.Time
}

func (f *fakeLogStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q StoredQuery
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.starts = append(f.starts, q.Start)
	w.Header().Set("Content-Type", "application/json")
	if f.fail {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": "loki down"}) //nolint:errcheck // test response
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": StoredPage{Lines: []StoredLine{{Time: q.End.Add(-time.Second), Line: "hello"}}}}) //nolint:errcheck // test response
}

// pagedLogStore holds fixed lines and answers newest first, one line a page.
type pagedLogStore struct{ lines []StoredLine }

func (p *pagedLogStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q StoredQuery
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var in []StoredLine
	for i := len(p.lines) - 1; i >= 0; i-- {
		l := p.lines[i]
		if !l.Time.Before(q.Start) && l.Time.Before(q.End) {
			in = append(in, l)
		}
	}
	skip := 0
	if q.Cursor != "" {
		skip = int(q.Cursor[0] - '0')
	}
	page := StoredPage{}
	if skip < len(in) {
		page.Lines = in[skip : skip+1]
		if skip+1 < len(in) {
			page.NextCursor = string(rune('0' + skip + 1))
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": page}) //nolint:errcheck // test response
}

// TestStoredLogLinesPastTheCapAreReadNextRun: a window holding more lines than the per-run cap is
// finished over the following runs; no line is skipped.
func TestStoredLogLinesPastTheCapAreReadNextRun(t *testing.T) {
	base := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	store := &pagedLogStore{}
	for i := 0; i < 5; i++ {
		store.lines = append(store.lines, StoredLine{Time: base.Add(time.Duration(i) * time.Minute), Line: "line" + string(rune('0'+i))})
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
	seen := map[string]bool{}
	emit := func(c leakscanc.Chunk) error {
		for _, l := range store.lines {
			if strings.Contains(string(c.Text), l.Line) {
				seen[l.Line] = true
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
	if len(seen) != 5 {
		t.Fatalf("lines read across runs = %v, want all 5", seen)
	}
}

// TestStoredLogWindowResumesAfterAFailedRun: a window that failed is read again from the same start
// by the next run; only a window read in full moves the start forward.
func TestStoredLogWindowResumesAfterAFailedRun(t *testing.T) {
	plugin := &fakeLogStore{}
	stored := &storedService{
		plugins: plugin,
		store: func() (plugincaps.Capability, bool) {
			return plugincaps.Capability{Plugin: "loki", Routes: map[string]string{"query": "/api/loki/query"}}, true
		},
	}
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	src := storedLeakSource{stored: stored, now: func() time.Time { return now }}
	cursors := map[string]string{}
	scope := leakscanc.Scope{
		Cursor:    func(_ context.Context, k string) string { return cursors[k] },
		SetCursor: func(_ context.Context, k, v string) error { cursors[k] = v; return nil },
	}
	emit := func(leakscanc.Chunk) error { return nil }
	scan := func() error {
		return src.scanEnvironments(context.Background(), []string{"env1"}, scope, emit)
	}

	plugin.fail = true
	if err := scan(); err == nil {
		t.Fatal("a failing store was not reported")
	}
	firstStart := plugin.starts[0]
	if !firstStart.Equal(now.Add(-storedLeakFirstWindow)) {
		t.Fatalf("first window starts %v", firstStart)
	}

	now = now.Add(6 * time.Hour)
	plugin.fail = false
	if err := scan(); err != nil {
		t.Fatal(err)
	}
	if got := plugin.starts[1]; !got.Equal(firstStart) {
		t.Fatalf("after a failed run the window starts %v, want the failed window's start %v", got, firstStart)
	}

	secondEnd := now
	now = now.Add(6 * time.Hour)
	if err := scan(); err != nil {
		t.Fatal(err)
	}
	if got := plugin.starts[2]; !got.Equal(secondEnd) {
		t.Fatalf("after a complete run the window starts %v, want its end %v", got, secondEnd)
	}
}
